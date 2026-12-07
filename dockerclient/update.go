package dockerclient

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/api/types/container"
	"github.com/docker/docker/api/types/network"
	"github.com/docker/docker/client"
	specs "github.com/opencontainers/image-spec/specs-go/v1"
)

// ErrUpdateRolledBack 标识升级失败且已触发自动回滚
var ErrUpdateRolledBack = errors.New("update rolled back")

// UpdateOptions 容器更新参数选项
type UpdateOptions struct {
	DockerhubMirrors []string
	GHCRMirrors      []string
}

// pullImageWithMirrors 拉取镜像
func pullImageWithMirrors(ctx context.Context, cli *client.Client, imageName string, opts UpdateOptions, logChan chan<- string) (io.ReadCloser, error) {
	authHeader := getAuthHeader(imageName)
	pullOpts := types.ImagePullOptions{RegistryAuth: authHeader}

	registry, repo, tag := parseImage(imageName)
	isDockerHub := (registry == "registry-1.docker.io" || registry == "docker.io" || registry == "index.docker.io")
	isGHCR := (registry == "ghcr.io")

	var targetMirrors []string
	var registryName string

	if isDockerHub {
		targetMirrors = opts.DockerhubMirrors
		registryName = "DockerHub"
	} else if isGHCR {
		targetMirrors = opts.GHCRMirrors
		registryName = "GHCR"
	}

	if len(targetMirrors) > 0 {
		seen := make(map[string]bool)
		for _, m := range targetMirrors {
			m = strings.TrimSpace(m)
			if m == "" || seen[m] {
				continue
			}
			seen[m] = true

			mirrorHost := strings.TrimPrefix(m, "https://")
			mirrorHost = strings.TrimPrefix(mirrorHost, "http://")
			mirrorHost = strings.TrimSuffix(mirrorHost, "/")

			var tempImageName string
			fullPath := repo
			if tag != "" && tag != "latest" {
				fullPath = repo + ":" + tag
			}
			tempImageName = fmt.Sprintf("%s/%s", mirrorHost, fullPath)

			cleanTempTag := func() {
				_, _ = cli.ImageRemove(ctx, tempImageName, types.ImageRemoveOptions{PruneChildren: false})
			}

			logChan <- fmt.Sprintf("[INFO] 检测到 %s 镜像，尝试通过镜像源 %s 加速拉取...", registryName, mirrorHost)

			reader, err := cli.ImagePull(ctx, tempImageName, pullOpts)
			if err != nil {
				logChan <- fmt.Sprintf("[WARN] 通过加速源 %s 拉取失败: %s. 尝试下一个...", mirrorHost, err.Error())
				cleanTempTag()
				continue
			}

			consumePullProgress(reader, logChan)
			_ = reader.Close()

			logChan <- fmt.Sprintf("[INFO] 临时加速拉取成功，正在为镜像打标回官方原名: %s", imageName)
			if err := cli.ImageTag(ctx, tempImageName, imageName); err != nil {
				logChan <- fmt.Sprintf("[WARN] 打标回原名失败: %s", err.Error())
				cleanTempTag()
				continue
			}

			logChan <- fmt.Sprintf("[INFO] 正在清理临时镜像源冗余标签: %s", tempImageName)
			cleanTempTag()

			return io.NopCloser(strings.NewReader(`{"status":"Success"}`)), nil
		}
		logChan <- "[WARN] 所有配置的镜像源均已尝试拉取失败，将降级为官方直接拉取..."
	}

	return cli.ImagePull(ctx, imageName, pullOpts)
}

// getAuthHeader 获取对应镜像 Registry 的 Base64 Auth 凭证
func getAuthHeader(imageName string) string {
	if GlobalCredentialsProvider == nil {
		return ""
	}
	registry, _, _ := parseImage(imageName)
	if username, password, ok := GlobalCredentialsProvider.GetCredential(context.Background(), registry); ok {
		authConfig := map[string]string{
			"username": username,
			"password": password,
		}
		if authBytes, err := json.Marshal(authConfig); err == nil {
			return base64.StdEncoding.EncodeToString(authBytes)
		}
	}
	return ""
}

// consumePullProgress 解析 Docker API 拉取流进度并输出日志
func consumePullProgress(reader io.Reader, logChan chan<- string) {
	dec := json.NewDecoder(reader)
	for {
		var pullStatus map[string]interface{}
		if err := dec.Decode(&pullStatus); err != nil {
			break
		}
		statusMsg, _ := pullStatus["status"].(string)
		progressDetail, _ := pullStatus["progress"].(string)
		if statusMsg != "" {
			if progressDetail != "" {
				logChan <- fmt.Sprintf("[INFO] %s %s", statusMsg, progressDetail)
			} else {
				logChan <- fmt.Sprintf("[INFO] %s", statusMsg)
			}
		}
	}
}

// isDigestOnlyImageRef 判断镜像引用是否为空或裸摘要 ID（如 sha256:...）
func isDigestOnlyImageRef(imageName string) bool {
	trimmed := strings.TrimSpace(imageName)
	if trimmed == "" {
		return true
	}
	if strings.Contains(trimmed, "/") || strings.Contains(trimmed, "@") {
		return false
	}
	lower := strings.ToLower(trimmed)
	return lower == "sha256" || lower == "sha512" ||
		strings.HasPrefix(lower, "sha256:") || strings.HasPrefix(lower, "sha512:")
}

// extractRepoBase 提取镜像引用的仓库路径部分（兼容带端口私有仓与 @digest）
func extractRepoBase(imageName string) string {
	trimmed := strings.TrimSpace(imageName)
	if isDigestOnlyImageRef(trimmed) {
		return ""
	}
	if idx := strings.Index(trimmed, "@"); idx != -1 {
		trimmed = trimmed[:idx]
	}
	lastSlash := strings.LastIndex(trimmed, "/")
	lastColon := strings.LastIndex(trimmed, ":")
	if lastColon > lastSlash {
		trimmed = trimmed[:lastColon]
	}
	if isDigestOnlyImageRef(trimmed) {
		return ""
	}
	return trimmed
}

// findUsableRepoTag 从本地镜像元数据提取首个可用的非临时 RepoTag
func findUsableRepoTag(imgInspect types.ImageInspect) string {
	for _, tag := range imgInspect.RepoTags {
		t := strings.TrimSpace(tag)
		if t == "" || t == "<none>:<none>" || strings.Contains(t, ":du_bak_") || isDigestOnlyImageRef(t) {
			continue
		}
		return t
	}
	return ""
}

// findUsableRepoDigest 从本地镜像元数据提取首个可用的 repo@digest 引用
func findUsableRepoDigest(imgInspect types.ImageInspect) string {
	for _, rd := range imgInspect.RepoDigests {
		d := strings.TrimSpace(rd)
		idx := strings.Index(d, "@")
		if idx <= 0 {
			continue
		}
		repo := d[:idx]
		if repo == "<none>" || isDigestOnlyImageRef(repo) {
			continue
		}
		return d
	}
	return ""
}

// resolveUpdateImages 校验并解析容器原镜像名与目标拉取镜像名
func resolveUpdateImages(configImage, targetImage string, oldImgInspect *types.ImageInspect) (originalImage, pullImage string, repairedFromTag bool, err error) {
	rawConfig := strings.TrimSpace(configImage)
	configBroken := isDigestOnlyImageRef(rawConfig)

	if !configBroken {
		originalImage = rawConfig
	} else if oldImgInspect != nil {
		if tag := findUsableRepoTag(*oldImgInspect); tag != "" {
			originalImage = tag
			repairedFromTag = true
		} else if digestRef := findUsableRepoDigest(*oldImgInspect); digestRef != "" {
			originalImage = digestRef
		}
	}

	target := strings.TrimSpace(targetImage)
	if target != "" {
		if isDigestOnlyImageRef(target) {
			return "", "", false, fmt.Errorf("目标镜像引用非法: %s", target)
		}
		if strings.Contains(target, ":") {
			return originalImage, target, repairedFromTag, nil
		}
		baseImage := extractRepoBase(originalImage)
		if baseImage == "" {
			return "", "", false, fmt.Errorf("容器镜像引用已损坏 (%s)，请指定完整镜像名或通过 Compose 重建容器", rawConfig)
		}
		return originalImage, baseImage + ":" + target, repairedFromTag, nil
	}

	if originalImage == "" || isDigestOnlyImageRef(originalImage) {
		return "", "", false, fmt.Errorf("容器镜像引用已损坏 (%s)，无法识别仓库与标签，请通过 Compose 或手动重建容器恢复", rawConfig)
	}
	if configBroken && !repairedFromTag {
		return "", "", false, fmt.Errorf("容器镜像引用已损坏 (%s)，仅检测到摘要引用 (%s) 且缺少标签，请通过 Compose 或手动重建容器恢复", rawConfig, originalImage)
	}

	return originalImage, originalImage, repairedFromTag, nil
}

// resolveRollbackImage 确定回滚重建时容器应使用的合法镜像引用
func resolveRollbackImage(originalImage, oldImageID string, oldImgInspect *types.ImageInspect) (rollbackImage string, canRetag bool) {
	orig := strings.TrimSpace(originalImage)
	if !isDigestOnlyImageRef(orig) {
		return orig, !strings.Contains(orig, "@")
	}
	if oldImgInspect != nil {
		if tag := findUsableRepoTag(*oldImgInspect); tag != "" {
			return tag, true
		}
		if digestRef := findUsableRepoDigest(*oldImgInspect); digestRef != "" {
			return digestRef, false
		}
	}
	return oldImageID, false
}

// getTempProtectTag 生成旧镜像临时保护 Tag 名称，镜像引用非法时返回空字符串
func getTempProtectTag(imageName, containerName string) string {
	baseImage := extractRepoBase(imageName)
	if baseImage == "" {
		return ""
	}
	cleanName := strings.ReplaceAll(containerName, "/", "_")
	return fmt.Sprintf("%s:du_bak_%s", baseImage, cleanName)
}

// rollbackSpec 封装自动回滚所需的容器与镜像上下文
type rollbackSpec struct {
	oldImageID       string
	newImageID       string
	originalImage    string
	targetImage      string
	tempBakTag       string
	containerName    string
	inspect          types.ContainerJSON
	oldImgInspect    *types.ImageInspect
	networkingConfig *network.NetworkingConfig
}

// ApplyUpdate 拉取镜像并重建容器 (Watchtower/Portainer 纯 Spec 克隆极速重建模式)
func ApplyUpdate(ctx context.Context, name string, targetImage string, opts UpdateOptions, logChan chan<- string) error {
	logChan <- fmt.Sprintf("[INFO] 开始修改容器版本: %s", name)

	cli, err := NewLocalClient()
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 无法连接 Docker 引擎: %s", err.Error())
		return err
	}
	defer cli.Close()

	inspect, err := cli.ContainerInspect(ctx, name)
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 找不到容器 %s: %s", name, err.Error())
		return err
	}

	oldID := inspect.ID
	oldImageID := inspect.Image
	var oldImgInspect *types.ImageInspect
	if oldImageID != "" {
		if imgInfo, _, imgErr := cli.ImageInspectWithRaw(ctx, oldImageID); imgErr == nil {
			oldImgInspect = &imgInfo
		}
	}

	originalImage, imageName, repairedFromTag, resolveErr := resolveUpdateImages(inspect.Config.Image, targetImage, oldImgInspect)
	if resolveErr != nil {
		logChan <- fmt.Sprintf("[ERROR] %s", resolveErr.Error())
		return resolveErr
	}
	if repairedFromTag {
		logChan <- fmt.Sprintf("[WARN] 检测到容器镜像引用为镜像 ID (%s)，已从本地镜像标签自动恢复为: %s", inspect.Config.Image, originalImage)
	}
	if targetImage != "" {
		logChan <- fmt.Sprintf("[INFO] 指定目标修改版本/镜像: %s", imageName)
	}

	logChan <- fmt.Sprintf("[INFO] 容器名: %s", name)
	logChan <- fmt.Sprintf("[INFO] 镜像源: %s", imageName)

	// 为旧镜像绑定临时保护标签，防止新镜像 Pull 后旧镜像脱标沦为 <none>
	tempBakTag := getTempProtectTag(originalImage, name)
	if tempBakTag == "" {
		tempBakTag = getTempProtectTag(imageName, name)
	}
	if tempBakTag != "" {
		if err := cli.ImageTag(ctx, oldImageID, tempBakTag); err != nil {
			logChan <- fmt.Sprintf("[WARN] 为旧镜像绑定临时保护标签失败: %s", err.Error())
		} else {
			logChan <- fmt.Sprintf("[INFO] 已成功为旧镜像绑定临时保护标签: %s", tempBakTag)
		}
		defer func() {
			_, _ = cli.ImageRemove(ctx, tempBakTag, types.ImageRemoveOptions{PruneChildren: false})
		}()
	} else {
		logChan <- "[WARN] 跳过绑定旧镜像临时保护标签: 当前镜像引用缺少有效仓库名"
	}

	// 解析保存原始容器的全量网络 EndpointSettings
	networkingConfig := &network.NetworkingConfig{
		EndpointsConfig: make(map[string]*network.EndpointSettings),
	}
	for netName, netConfig := range inspect.NetworkSettings.Networks {
		var ipamConfig *network.EndpointIPAMConfig
		if netConfig.IPAMConfig != nil {
			ipamConfig = &network.EndpointIPAMConfig{
				IPv4Address: netConfig.IPAMConfig.IPv4Address,
				IPv6Address: netConfig.IPAMConfig.IPv6Address,
			}
		}
		networkingConfig.EndpointsConfig[netName] = &network.EndpointSettings{
			IPAMConfig: ipamConfig,
			Aliases:    netConfig.Aliases,
		}
	}

	logChan <- "[INFO] 正在拉取最新镜像..."
	reader, err := pullImageWithMirrors(ctx, cli, imageName, opts, logChan)
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 镜像拉取失败: %s", err.Error())
		return err
	}
	defer reader.Close()

	consumePullProgress(reader, logChan)

	var newImageID string
	var targetPlatform *specs.Platform
	if newImageInspect, _, inspectErr := cli.ImageInspectWithRaw(ctx, imageName); inspectErr == nil {
		newImageID = newImageInspect.ID
		if newImageInspect.Os != "" && newImageInspect.Architecture != "" {
			targetPlatform = &specs.Platform{
				OS:           newImageInspect.Os,
				Architecture: newImageInspect.Architecture,
				Variant:      newImageInspect.Variant,
			}
		}
	}

	logChan <- "[INFO] 正在停止旧容器..."
	stopTimeout := 30
	_ = cli.ContainerStop(ctx, oldID, container.StopOptions{Timeout: &stopTimeout})

	logChan <- "[INFO] 正在移除旧容器以释放名称与网络资源..."
	err = cli.ContainerRemove(ctx, oldID, types.ContainerRemoveOptions{Force: true})
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 移除旧容器失败: %s", err.Error())
		return err
	}

	// 若 Config.Hostname 为自动生成的 12 位 Short ID，自动清洗重置
	if len(oldID) >= 12 && strings.HasPrefix(inspect.Config.Hostname, oldID[:12]) {
		inspect.Config.Hostname = ""
	}

	rbSpec := rollbackSpec{
		oldImageID:       oldImageID,
		newImageID:       newImageID,
		originalImage:    originalImage,
		targetImage:      imageName,
		tempBakTag:       tempBakTag,
		containerName:    name,
		inspect:          inspect,
		oldImgInspect:    oldImgInspect,
		networkingConfig: networkingConfig,
	}

	logChan <- "[INFO] 正在使用新镜像重建容器..."
	inspect.Config.Image = imageName
	newContainer, err := cli.ContainerCreate(
		ctx,
		inspect.Config,
		inspect.HostConfig,
		networkingConfig,
		targetPlatform,
		name,
	)
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 创建新容器失败: %s, 正在触发回滚...", err.Error())
		_rollback(ctx, cli, rbSpec, logChan)
		return fmt.Errorf("%w: %v", ErrUpdateRolledBack, err)
	}

	logChan <- "[INFO] 启动新容器..."
	err = cli.ContainerStart(ctx, newContainer.ID, types.ContainerStartOptions{})
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 启动新容器失败: %s, 正在触发回滚...", err.Error())
		_ = cli.ContainerRemove(ctx, newContainer.ID, types.ContainerRemoveOptions{Force: true})
		_rollback(ctx, cli, rbSpec, logChan)
		return fmt.Errorf("%w: %v", ErrUpdateRolledBack, err)
	}

	logChan <- "[INFO] 正在观察新容器运行稳定性 (6s)..."
	stayUp := true
	var checkErr error
	for i := 1; i <= 6; i++ {
		time.Sleep(1 * time.Second)
		newInspect, err := cli.ContainerInspect(ctx, name)
		if err != nil {
			checkErr = err
			stayUp = false
			break
		}
		if newInspect.State.Restarting || (newInspect.State.ExitCode != 0 && !newInspect.State.Running) {
			checkErr = fmt.Errorf("容器异常退出或陷入异常重启 (Status: %s, ExitCode: %d)", newInspect.State.Status, newInspect.State.ExitCode)
			stayUp = false
			break
		}
		if !newInspect.State.Running {
			if newInspect.State.ExitCode == 0 && newInspect.State.Status == "exited" {
				logChan <- "[INFO] 探测到单次任务容器已正常执行完毕退出 (ExitCode: 0)"
				break
			}
			checkErr = fmt.Errorf("容器未持续正常运行 (Status: %s)", newInspect.State.Status)
			stayUp = false
			break
		}
	}
	if !stayUp {
		reason := "容器未持续运行或已退出"
		if checkErr != nil {
			reason = checkErr.Error()
		}
		logChan <- fmt.Sprintf("[ERROR] 新容器健康检查失败: %s, 正在自动回滚...", reason)
		_ = cli.ContainerRemove(ctx, newContainer.ID, types.ContainerRemoveOptions{Force: true})
		_rollback(ctx, cli, rbSpec, logChan)
		return fmt.Errorf("%w: container failed to stay up: %s", ErrUpdateRolledBack, reason)
	}

	logChan <- "[INFO] 容器版本修改成功并运行中"
	logChan <- "[INFO] 容器版本修改任务全部完成"
	return nil
}

// _rollback 使用旧镜像 Spec 与原始镜像引用重建并还原旧容器
func _rollback(ctx context.Context, cli *client.Client, spec rollbackSpec, logChan chan<- string) {
	logChan <- "[INFO] 正在执行回滚，重建恢复原服务..."

	rollbackImage, canRetag := resolveRollbackImage(spec.originalImage, spec.oldImageID, spec.oldImgInspect)
	containerImage := rollbackImage

	// 1. 将原始 Tag 重新绑定给旧 Image ID
	if spec.oldImageID != "" && canRetag {
		if tagErr := cli.ImageTag(ctx, spec.oldImageID, rollbackImage); tagErr != nil {
			logChan <- fmt.Sprintf("[WARN] 恢复旧镜像标签 %s 失败: %s", rollbackImage, tagErr.Error())
			if spec.oldImgInspect != nil {
				if digestRef := findUsableRepoDigest(*spec.oldImgInspect); digestRef != "" {
					containerImage = digestRef
				} else {
					containerImage = spec.oldImageID
				}
			} else {
				containerImage = spec.oldImageID
			}
		} else {
			logChan <- fmt.Sprintf("[INFO] 已成功将镜像标签 %s 重新绑定回原旧镜像", rollbackImage)
		}
	}

	// 2. 清理故障新镜像
	if spec.newImageID != "" && spec.newImageID != spec.oldImageID {
		logChan <- "[INFO] 正在清理拉取到的故障新镜像..."
		if spec.targetImage != "" && spec.targetImage != rollbackImage {
			_, _ = cli.ImageRemove(ctx, spec.targetImage, types.ImageRemoveOptions{Force: false, PruneChildren: false})
		}
		_, _ = cli.ImageRemove(ctx, spec.newImageID, types.ImageRemoveOptions{Force: false, PruneChildren: true})
	}

	// 3. 将 inspect.Config.Image 恢复为合法原始镜像引用（避免写入裸 sha256 ID）
	spec.inspect.Config.Image = containerImage

	// 4. 重新创建旧容器
	recoveredContainer, err := cli.ContainerCreate(
		ctx,
		spec.inspect.Config,
		spec.inspect.HostConfig,
		spec.networkingConfig,
		nil,
		spec.containerName,
	)
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 回滚创建旧容器失败: %s, 需人工介入确认!", err.Error())
		return
	}

	// 5. 启动恢复的旧容器
	err = cli.ContainerStart(ctx, recoveredContainer.ID, types.ContainerStartOptions{})
	if err != nil {
		logChan <- fmt.Sprintf("[ERROR] 回滚启动旧容器失败: %s, 需人工介入确认!", err.Error())
	} else {
		logChan <- "[INFO] 回滚恢复成功，原容器已重新重建并上线运行"
	}

	// 6. 清理临时保护 Tag
	if spec.tempBakTag != "" {
		_, _ = cli.ImageRemove(ctx, spec.tempBakTag, types.ImageRemoveOptions{PruneChildren: false})
	}
}


