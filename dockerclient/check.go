package dockerclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"docker-updater/db"
	"docker-updater/utils"

	"github.com/docker/docker/api/types"
	"github.com/docker/docker/client"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	v1 "github.com/google/go-containerregistry/pkg/v1"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// CredentialsProvider 凭证获取接口
type CredentialsProvider interface {
	GetCredential(ctx context.Context, registry string) (username, password string, ok bool)
}

// GlobalCredentialsProvider 全局凭证提供者
var GlobalCredentialsProvider CredentialsProvider

// parseImage 使用开源库解析镜像名称中的 registry, repo 和 tag
func parseImage(imageName string) (registry string, repo string, tag string) {
	ref, err := name.ParseReference(imageName)
	if err != nil {
		return "registry-1.docker.io", imageName, "latest"
	}
	return ref.Context().RegistryStr(), ref.Context().RepositoryStr(), ref.Identifier()
}

// semverRegexp 提取语义化版本
var semverRegexp = regexp.MustCompile(`^v?(\d+(?:\.\d+)+(?:-[a-zA-Z0-9._-]+)?)`)

// semverLooseRegexp 不锚定行首，用于 label 值带前缀/后缀的场景。
// 例：linuxserver 的 label 是 `release-5.1.4_v1.2.20-ls103`，
// 锚定正则匹配不到，旧逻辑会退回 tag，把 `5.1.4-libtorrentv1` 当成版本号。
var semverLooseRegexp = regexp.MustCompile(`v?\d+(?:\.\d+)+(?:-[a-zA-Z0-9.-]+)?`)

// CompareSemver 按语义化版本规则比较两个版本串，返回 -1/0/1。
// 任一侧无法解析时返回 0（视为相等，调用方按「不可比」处理）。
func CompareSemver(a, b string) int {
	pa, prea := splitSemver(a)
	pb, preb := splitSemver(b)
	if pa == nil || pb == nil {
		return 0
	}
	n := len(pa)
	if len(pb) > n {
		n = len(pb)
	}
	for i := 0; i < n; i++ {
		x, y := 0, 0
		if i < len(pa) {
			x = pa[i]
		}
		if i < len(pb) {
			y = pb[i]
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	return comparePrerelease(prea, preb)
}

// splitSemver 拆分出数字段与预发布后缀
func splitSemver(v string) ([]int, string) {
	v = strings.TrimSpace(v)
	v = strings.TrimPrefix(v, "v")
	if v == "" {
		return nil, ""
	}
	core, pre := v, ""
	if i := strings.IndexByte(v, '-'); i >= 0 {
		core, pre = v[:i], v[i+1:]
	}
	nums := make([]int, 0, 3)
	for _, part := range strings.Split(core, ".") {
		n, err := strconv.Atoi(part)
		if err != nil {
			return nil, ""
		}
		nums = append(nums, n)
	}
	if len(nums) == 0 {
		return nil, ""
	}
	return nums, pre
}

// comparePrerelease 比较预发布段：正式版 > 预发布版，数字段 < 字母段
func comparePrerelease(a, b string) int {
	if a == b {
		return 0
	}
	if a == "" {
		return 1
	}
	if b == "" {
		return -1
	}
	as := strings.Split(a, ".")
	bs := strings.Split(b, ".")
	for i := 0; i < len(as) && i < len(bs); i++ {
		x, y := as[i], bs[i]
		xn, xErr := strconv.Atoi(x)
		yn, yErr := strconv.Atoi(y)
		if xErr == nil && yErr == nil {
			if xn != yn {
				if xn < yn {
					return -1
				}
				return 1
			}
			continue
		}
		if xErr == nil {
			return -1
		}
		if yErr == nil {
			return 1
		}
		if x != y {
			if x < y {
				return -1
			}
			return 1
		}
	}
	if len(as) != len(bs) {
		if len(as) < len(bs) {
			return -1
		}
		return 1
	}
	return 0
}


// ExtractImageBuildDate 取镜像的构建日期（YYYY-MM-DD）。
// 部分镜像压根不写版本 label（cloudflared / easytier / openwrt-istoreos 之类），
// 这时用构建日期比裸 digest 更容易判断新旧。
func ExtractImageBuildDate(imageInspect types.ImageInspect) string {
	if imageInspect.Config != nil {
		labels := imageInspect.Config.Labels
		for _, key := range []string{
			"org.opencontainers.image.created",
			"CI_BUILD_DATE",
			"org.label-schema.build-date",
			"build-date",
		} {
			if v, ok := labels[key]; ok {
				if d := normalizeBuildDate(v); d != "" {
					return d
				}
			}
		}
	}
	return normalizeBuildDate(imageInspect.Created)
}

func normalizeBuildDate(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05", "2006-01-02 15:04:05", "2006-01-02"} {
		if t, err := time.Parse(layout, raw); err == nil {
			return t.Format("2006-01-02")
		}
	}
	if len(raw) >= 10 && raw[4] == '-' && raw[7] == '-' {
		return raw[:10]
	}
	return ""
}

// ExtractSemanticVersion 解析镜像或环境变量中的版本号
func ExtractSemanticVersion(labels map[string]string, env []string, imageName string) string {
	if labels != nil {
		labelKeys := []string{
			"org.opencontainers.image.version",
			"org.label-schema.version",
			"version",
			"app.kubernetes.io/version",
			// 有些镜像用大写键（IYUUPlus 就是 Version=8.3.3），以前漏读
			"Version",
			"VERSION",
			"app_version",
		}
		for _, key := range labelKeys {
			if val, ok := labels[key]; ok && strings.TrimSpace(val) != "" {
				val = strings.TrimSpace(val)
				if m := semverLooseRegexp.FindString(val); m != "" {
					return m
				}
			}
		}
	}

	if imageName != "" {
		parts := strings.Split(imageName, ":")
		if len(parts) > 1 {
			tag := parts[len(parts)-1]
			if idx := strings.Index(tag, "@"); idx != -1 {
				tag = tag[:idx]
			}
			if tag != "" && tag != "latest" && tag != "main" && tag != "master" && tag != "dev" && tag != "test" && tag != "stable" {
				match := semverRegexp.FindString(tag)
				if match != "" {
					return match
				}
			}
		}
	}

	for _, e := range env {
		parts := strings.SplitN(e, "=", 2)
		if len(parts) == 2 {
			k, v := parts[0], strings.TrimSpace(parts[1])
			if (k == "VERSION" || k == "APP_VERSION" || k == "RELEASE_VERSION" || k == "BUILD_VERSION") && v != "" {
				if semverRegexp.MatchString(v) || len(v) <= 15 {
					return v
				}
			}
		}
	}

	return ""
}

// UpdateCheckResult 容器版本检测结果
type UpdateCheckResult struct {
	ContainerName  string
	Image          string
	LocalDigest    string
	RemoteDigest   string
	LocalVersion   string
	RemoteVersion  string
	CheckedAt      string
	ComposeProject string
	HasUpdate      bool
	CheckMethod    string
}

// checkItem 待检测容器结构体
type checkItem struct {
	containerName  string
	composeProject string
	imageName      string
	localVersion   string
	imageInspect   types.ImageInspect
}

// checkResult 镜像检测结果
type checkResult struct {
	item          checkItem
	localDigest   string
	remoteDigest  string
	remoteVersion string
	hasUpdate     bool
	checkMethod   string
	err           error
}

// getGCRAuth 获取 gcr 鉴权凭证
func getGCRAuth(ctx context.Context, registry string) authn.Authenticator {
	if GlobalCredentialsProvider != nil {
		if username, password, ok := GlobalCredentialsProvider.GetCredential(ctx, registry); ok {
			return &authn.Basic{Username: username, Password: password}
		}
	}
	return authn.Anonymous
}

// dockerUserAgent 伪装成 docker 客户端的 UA。
// 部分镜像加速源会拦掉 Go 默认 UA（Go-http-client/1.1）直接回 403，
// 实测 docker.xuanyuan.me / docker.amingg.com 属于这一类。
const dockerUserAgent = "docker/27.1.1 go/go1.22.5 git-commit/9f9e405 kernel/6.6 os/linux arch/amd64"

// uaTransport 给所有 registry 请求补 docker UA。
type uaTransport struct {
	base http.RoundTripper
}

func (t *uaTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	req.Header.Set("User-Agent", dockerUserAgent)
	return t.base.RoundTrip(req)
}

func getStandardTransport() http.RoundTripper {
	dialer := &net.Dialer{
		Timeout:   8 * time.Second,
		KeepAlive: 30 * time.Second,
	}

	return &uaTransport{base: &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return dialer.DialContext(ctx, "tcp4", addr)
		},
		TLSHandshakeTimeout: 8 * time.Second,
	}}
}

// getCandidateReferences 生成镜像源候选 Reference 列表。
// extraMirrors 用于补充 docker daemon 自身配置的 registry-mirrors：
// 应用设置里没填镜像源时，也能复用系统级的加速地址。
func getCandidateReferences(imageName string, extraMirrors []string) []name.Reference {
	var candidates []name.Reference

	ref, err := name.ParseReference(imageName)
	if err != nil {
		return candidates
	}

	reg := ref.Context().RegistryStr()
	repoPath := ref.Context().RepositoryStr()
	tagOrDigest := ref.Identifier()

	isDockerHub := reg == "index.docker.io" || reg == "docker.io" || reg == "registry-1.docker.io"
	isGHCR := reg == "ghcr.io"

	var mirrors []string
	if isDockerHub {
		mirrorsStr := db.GetSetting("dockerhub_mirrors", "[]")
		_ = json.Unmarshal([]byte(mirrorsStr), &mirrors)
		mirrors = append(mirrors, extraMirrors...)
	} else if isGHCR {
		mirrorsStr := db.GetSetting("ghcr_mirrors", "[]")
		_ = json.Unmarshal([]byte(mirrorsStr), &mirrors)
	}
	mirrors = dedupeNonEmpty(mirrors)

	for _, m := range mirrors {
		m = strings.TrimSpace(m)
		if m == "" {
			continue
		}
		u, parseErr := url.Parse(m)
		host := m
		if parseErr == nil && u.Host != "" {
			host = u.Host
		} else {
			host = strings.TrimPrefix(host, "https://")
			host = strings.TrimPrefix(host, "http://")
			host = strings.TrimSuffix(host, "/")
		}
		if host != "" {
			mirrorRefStr := fmt.Sprintf("%s/%s:%s", host, repoPath, tagOrDigest)
			if mRef, mErr := name.ParseReference(mirrorRefStr); mErr == nil {
				candidates = append(candidates, mRef)
			}
		}
	}

	candidates = append(candidates, ref)
	return candidates
}

// dedupeNonEmpty 去掉空值与重复项，保持原顺序
func dedupeNonEmpty(list []string) []string {
	seen := make(map[string]bool, len(list))
	out := make([]string, 0, len(list))
	for _, v := range list {
		k := strings.TrimSpace(v)
		if k == "" || seen[k] {
			continue
		}
		seen[k] = true
		out = append(out, k)
	}
	return out
}

// getDaemonRegistryMirrors 读取 docker daemon 配置的镜像加速地址
func getDaemonRegistryMirrors(ctx context.Context, cli *client.Client) []string {
	if cli == nil {
		return nil
	}
	info, err := cli.Info(ctx)
	if err != nil || info.RegistryConfig == nil {
		return nil
	}
	return info.RegistryConfig.Mirrors
}

// fetchRemoteMeta 读取远端镜像 config 中的版本号与 config digest（best-effort）。
// remoteDigest 是 hasUpdate 判定所用的 manifest digest：必须按同一个 digest 定位，
// 否则镜像加速源缓存滞后时会读出比 digest 更旧的版本号（曾出现本地 3.1.8 却读到 v3.1.2）。

func fetchRemoteMeta(ctx context.Context, candidateRefs []name.Reference, imageName, remoteDigest string, platform v1.Platform) (string, string) {
	for _, cRef := range candidateRefs {
		target := cRef
		if remoteDigest != "" {
			dRef, dErr := name.NewDigest(cRef.Context().Name() + "@" + remoteDigest)
			if dErr != nil {
				continue
			}
			target = dRef
		}
		// 15 秒：拿 config blob 走镜像源回源，10 秒常不够、25 秒又太长；
		// 只在「已判定有更新、要取远端版本号」时才走到这里，不影响常规扫描。
		subCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		auth := getGCRAuth(subCtx, target.Context().RegistryStr())
		img, imgErr := remote.Image(target,
			remote.WithAuth(auth),
			remote.WithPlatform(platform),
			remote.WithTransport(getStandardTransport()),
			remote.WithContext(subCtx))
		if imgErr != nil {
			cancel()
			continue
		}
		// config digest 即镜像内容哈希，用于复核「是否真的换了镜像」
		cd := ""
		if h, hErr := img.ConfigName(); hErr == nil {
			cd = h.String()
		}
		cfg, cfgErr := img.ConfigFile()
		cancel()
		if cfgErr != nil || cfg == nil {
			if cd != "" {
				return "", cd
			}
			continue
		}
		return ExtractSemanticVersion(cfg.Config.Labels, cfg.Config.Env, imageName), cd
	}
	return "", ""
}

// isSameImageContent 用 config digest 判定镜像内容是否真的变了。
// manifest digest 会因多架构 index 重建（某个非本机架构重新发布）而变化，
// 但 config digest 只随实际内容变化，用它复核可避免误报更新。
func isSameImageContent(imageInspect types.ImageInspect, remoteConfigDigest string) bool {
	if remoteConfigDigest == "" || imageInspect.ID == "" {
		return false
	}
	return strings.TrimPrefix(imageInspect.ID, "sha256:") == strings.TrimPrefix(remoteConfigDigest, "sha256:")
}

// applyContentCheck 在 manifest digest 判定有更新后，用 config digest 复核内容是否真的变化。
// 典型场景：上游只重建了其它架构的镜像，多架构 index 的 manifest digest 随之改变，
// 但本机架构的镜像内容一字未动 —— 此时不能算更新，否则会出现「报了更新却没版本号」。
func applyContentCheck(ctx context.Context, candidateRefs []name.Reference, imageName string, imageInspect types.ImageInspect, platform v1.Platform, remoteDigest string) (bool, string) {
	rv, remoteConfigDigest := fetchRemoteMeta(ctx, candidateRefs, imageName, remoteDigest, platform)
	if isSameImageContent(imageInspect, remoteConfigDigest) {
		utils.LogInfo("镜像 %s 的 manifest digest 已变化但 config digest 未变（%s），判定为多架构索引重建，按最新处理",
			imageName, remoteConfigDigest)
		return false, ""
	}
	return true, guardRemoteVersion(rv, imageInspect, imageName)
}

// guardRemoteVersion 校验远端版本号是否可信。
// 镜像加速源常缓存滞后，可能返回比本地更旧的版本号，这类值一律丢弃，
// 让前端退回显示 digest，避免出现「3.1.8 → 3.1.2」这种倒退展示。
func guardRemoteVersion(remoteVersion string, imageInspect types.ImageInspect, imageName string) string {
	if remoteVersion == "" {
		return ""
	}
	localVersion := ""
	if imageInspect.Config != nil {
		localVersion = ExtractSemanticVersion(imageInspect.Config.Labels, imageInspect.Config.Env, imageName)
	}
	if localVersion == "" {
		return remoteVersion
	}
	if CompareSemver(remoteVersion, localVersion) <= 0 {
		utils.LogWarning("镜像 %s 的远端版本号 %s 不高于本地 %s，判定为镜像源缓存滞后，改用 digest 展示",
			imageName, remoteVersion, localVersion)
		return ""
	}
	return remoteVersion
}

// resolveCheckImageName 解析用于远端检测的合法镜像引用，拦截裸摘要 ID
func resolveCheckImageName(configImage string, imageInspect types.ImageInspect) (string, error) {
	if !isDigestOnlyImageRef(configImage) {
		return strings.TrimSpace(configImage), nil
	}
	if tag := findUsableRepoTag(imageInspect); tag != "" {
		return tag, nil
	}
	return "", fmt.Errorf("容器镜像引用已损坏 (%s)，缺少有效仓库与标签，请通过 Compose 或手动重建容器恢复", configImage)
}

// checkImageUpdate 执行镜像更新比对
func checkImageUpdate(ctx context.Context, cli *client.Client, imageName string, imageInspect types.ImageInspect) (localDigest string, remoteDigest string, remoteVersion string, hasUpdate bool, checkMethod string, err error) {
	resolvedImage, resolveErr := resolveCheckImageName(imageName, imageInspect)
	if resolveErr != nil {
		return "", "", "", false, "RepoDigest", resolveErr
	}
	imageName = resolvedImage

	transport := getStandardTransport()
	candidateRefs := getCandidateReferences(imageName, getDaemonRegistryMirrors(ctx, cli))

	platform := v1.Platform{
		Architecture: imageInspect.Architecture,
		OS:           imageInspect.Os,
		Variant:      imageInspect.Variant,
	}

	if len(imageInspect.RepoDigests) > 0 {
		localDigestsSet := make(map[string]bool)
		for _, rd := range imageInspect.RepoDigests {
			if parts := strings.SplitN(rd, "@", 2); len(parts) == 2 {
				cleanHash := strings.TrimPrefix(parts[1], "sha256:")
				localDigestsSet[cleanHash] = true
				if localDigest == "" {
					localDigest = parts[1]
				}
			}
		}

		authHeader := getAuthHeader(imageName)
		distInspect, distErr := cli.DistributionInspect(ctx, imageName, authHeader)
		if distErr == nil && distInspect.Descriptor.Digest.String() != "" {
			remoteDigest = distInspect.Descriptor.Digest.String()
			cleanRemote := strings.TrimPrefix(remoteDigest, "sha256:")
			hasUpdate = !localDigestsSet[cleanRemote]
			if hasUpdate {
				hasUpdate, remoteVersion = applyContentCheck(ctx, candidateRefs, imageName, imageInspect, platform, remoteDigest)
			}
			return localDigest, remoteDigest, remoteVersion, hasUpdate, "RepoDigest", nil
		}

		var lastErr error = distErr
		for _, cRef := range candidateRefs {
			subCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
			auth := getGCRAuth(subCtx, cRef.Context().RegistryStr())
			desc, headErr := remote.Head(cRef, remote.WithAuth(auth), remote.WithTransport(transport), remote.WithContext(subCtx))
			if headErr == nil && desc.Digest.String() != "" {
				remoteDigest = desc.Digest.String()
				cleanRemote := strings.TrimPrefix(remoteDigest, "sha256:")
				hasUpdate = !localDigestsSet[cleanRemote]
				if hasUpdate {
					hasUpdate, remoteVersion = applyContentCheck(ctx, candidateRefs, imageName, imageInspect, platform, remoteDigest)
				}
				cancel()
				return localDigest, remoteDigest, remoteVersion, hasUpdate, "RepoDigest", nil
			}
			if headErr != nil {
				lastErr = headErr
			}
			cancel()
		}

		return "", "", "", false, "RepoDigest", fmt.Errorf("RepoDigest 检测失败: %w", lastErr)
	}

	localDigest = imageInspect.ID
	if len(candidateRefs) == 0 {
		return "", "", "", false, "ConfigDigest", fmt.Errorf("解析镜像引用失败")
	}

	var lastConfigErr error
	for _, cRef := range candidateRefs {
		subCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		auth := getGCRAuth(subCtx, cRef.Context().RegistryStr())
		opts := []remote.Option{
			remote.WithAuth(auth),
			remote.WithPlatform(platform),
			remote.WithTransport(transport),
			remote.WithContext(subCtx),
		}

		img, imgErr := remote.Image(cRef, opts...)
		if imgErr != nil {
			lastConfigErr = imgErr
			cancel()
			continue
		}

		manifest, manErr := img.Manifest()
		if manErr != nil {
			lastConfigErr = manErr
			cancel()
			continue
		}

		remoteDigest = manifest.Config.Digest.String()
		cleanLocal := strings.TrimPrefix(localDigest, "sha256:")
		cleanRemote := strings.TrimPrefix(remoteDigest, "sha256:")
		hasUpdate = (cleanLocal != cleanRemote)

		if cfg, cfgErr := img.ConfigFile(); cfgErr == nil && cfg != nil {
			remoteVersion = ExtractSemanticVersion(cfg.Config.Labels, cfg.Config.Env, imageName)
		}

		cancel()
		return localDigest, remoteDigest, remoteVersion, hasUpdate, "ConfigDigest", nil
	}

	return localDigest, "", remoteVersion, false, "ConfigDigest", fmt.Errorf("Config Digest 降级检测失败: %w", lastConfigErr)
}

// logCheckResult 记录容器版本比对日志
func logCheckResult(containerName, checkMethod, localDigest, remoteDigest, localVersion, remoteVersion string, hasUpdate bool) {
	methodTag := fmt.Sprintf("[%s]", checkMethod)
	if checkMethod == "" {
		methodTag = "[RepoDigest]"
	}

	localHash := strings.TrimPrefix(localDigest, "sha256:")
	remoteHash := strings.TrimPrefix(remoteDigest, "sha256:")

	statusText := "检查完成，已是最新版本"
	if hasUpdate {
		statusText = "存在可用升级"
	}

	if localVersion != "" && remoteVersion != "" {
		utils.LogInfo("容器 %s %s %s (本地: version:%s sha256:%s, 远端: version:%s sha256:%s)",
			containerName, methodTag, statusText, localVersion, localHash, remoteVersion, remoteHash)
	} else {
		utils.LogInfo("容器 %s %s %s (本地: sha256:%s, 远端: sha256:%s)",
			containerName, methodTag, statusText, localHash, remoteHash)
	}
}

// OnTagLookupToggle 由 service 层注入，用于读取设置项 tag_lookup_enabled
var OnTagLookupToggle func() bool

// ScanLocalHostForUpdates 扫描本地活动容器镜像版本
func ScanLocalHostForUpdates(ctx context.Context, onResult func(UpdateCheckResult)) error {
	utils.LogInfo("开始全量扫描本地活动容器...")

	// 版本反查开关（设置项 tag_lookup_enabled，默认开）由上层通过 OnTagLookupToggle 注入
	if OnTagLookupToggle != nil {
		TagLookupEnabled = OnTagLookupToggle()
	}

	cli, err := NewLocalClient()
	if err != nil {
		utils.LogError("建立 Docker 引擎连接失败: %s", err.Error())
		return err
	}
	defer cli.Close()

	containers, err := cli.ContainerList(ctx, types.ContainerListOptions{})
	if err != nil {
		utils.LogError("获取本地容器列表失败: %s", err.Error())
		return err
	}

	nowStr := time.Now().UTC().Format(time.RFC3339)

	var deferList []db.DeferredUpdate
	db.DB.Find(&deferList)
	deferMap := make(map[string]db.DeferredUpdate)
	today := time.Now().Format("2006-01-02")
	for _, d := range deferList {
		deferMap[d.ContainerName] = d
	}

	var items []checkItem
	for _, c := range containers {
		name := ""
		if len(c.Names) > 0 {
			name = strings.TrimPrefix(c.Names[0], "/")
		}
		if name == "" {
			continue
		}

		if d, isDeferred := deferMap[name]; isDeferred && (d.Until == "forever" || d.Until > today) {
			utils.LogInfo("容器 %s 当前处于暂挂检测状态 (暂挂至: %s)，自动跳过扫描", name, d.Until)
			continue
		}

		inspect, err := cli.ContainerInspect(ctx, c.ID)
		if err != nil {
			utils.LogWarning("无法获取容器 %s 详情: %s", name, err.Error())
			continue
		}

		imageInspect, _, err := cli.ImageInspectWithRaw(ctx, inspect.Image)
		if err != nil {
			utils.LogWarning("无法获取镜像 %s 的 inspect 详情: %s", inspect.Config.Image, err.Error())
			continue
		}

		resolvedImage := inspect.Config.Image
		if candidate, resolveErr := resolveCheckImageName(inspect.Config.Image, imageInspect); resolveErr == nil {
			resolvedImage = candidate
		}

		localVersion := ExtractSemanticVersion(imageInspect.Config.Labels, imageInspect.Config.Env, resolvedImage)
		if localVersion == "" && inspect.Config != nil {
			localVersion = ExtractSemanticVersion(inspect.Config.Labels, inspect.Config.Env, resolvedImage)
		}
		composeProject := ""
		if inspect.Config.Labels != nil {
			composeProject = inspect.Config.Labels["com.docker.compose.project"]
		}

		items = append(items, checkItem{
			containerName:  name,
			composeProject: composeProject,
			imageName:      resolvedImage,
			localVersion:   localVersion,
			imageInspect:   imageInspect,
		})
	}

	if len(items) == 0 {
		utils.LogInfo("未发现需检查的容器，扫描结束")
		return nil
	}

	// 原版是 3 路并发；25 个容器要排 9 轮，配合每源 8 秒的超时就是几十秒。
	// 这里由 8 路并发（只发 HEAD / 取 manifest，不拉层，压力很小）。设置项 check_concurrency 可覆盖。
	maxConcurrent := 8
	if v := db.GetSetting("check_concurrency", ""); v != "" {
		if n, err := strconv.Atoi(v); err == nil && n >= 1 && n <= 32 {
			maxConcurrent = n
		}
	}
	sem := make(chan struct{}, maxConcurrent)
	resultCh := make(chan checkResult, len(items))

	var wg sync.WaitGroup
	for _, item := range items {
		wg.Add(1)
		go func(it checkItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			locDigest, remDigest, remVersion, hasUp, cMethod, checkErr := checkImageUpdate(ctx, cli, it.imageName, it.imageInspect)

			// 镜像自身没写版本 label、tag 也不带版本时，用 digest 去源端反查同 digest 的版本 tag。
			// 只对 manifest digest（RepoDigests）有效，config digest 对不上任何 tag。
			if TagLookupEnabled && cMethod == "RepoDigest" {
				// 远端版本号同样反查：很多镜像（cloudflared / danmu-api / lxserver）
				// label 里没版本，靠这条才能在「最新」列显示出版本而不是 sha256。
				if hasUp && remVersion == "" && remDigest != "" {
					if rv := LookupVersionByTagCached(ctx, it.imageName, remDigest, getDaemonRegistryMirrors(ctx, cli)); rv != "" {
						remVersion = rv
						utils.LogInfo("镜像 %s 通过远端 digest 反查到版本号 %s", it.imageName, rv)
					}
				}
			}

			if it.localVersion == "" && TagLookupEnabled && cMethod == "RepoDigest" && locDigest != "" {
				if v := LookupVersionByTagCached(ctx, it.imageName, locDigest, getDaemonRegistryMirrors(ctx, cli)); v != "" {
					it.localVersion = v
					utils.LogInfo("镜像 %s 通过 digest 反查到版本号 %s", it.imageName, v)
				}
			}

			resultCh <- checkResult{
				item:          it,
				localDigest:   locDigest,
				remoteDigest:  remDigest,
				remoteVersion: remVersion,
				hasUpdate:     hasUp,
				checkMethod:   cMethod,
				err:           checkErr,
			}
		}(item)
	}

	go func() {
		wg.Wait()
		close(resultCh)
	}()

	var updateCount int
	for res := range resultCh {
		if res.err != nil {
			utils.LogWarning("获取容器 %s 的远程 Registry 镜像 Digest 失败: %s", res.item.containerName, res.err.Error())
			continue
		}

		remoteVersion := res.remoteVersion
		logCheckResult(res.item.containerName, res.checkMethod, res.localDigest, res.remoteDigest, res.item.localVersion, remoteVersion, res.hasUpdate)
		if res.hasUpdate {
			updateCount++
		}

		if onResult != nil {
			onResult(UpdateCheckResult{
				ContainerName:  res.item.containerName,
				Image:          res.item.imageName,
				LocalDigest:    res.localDigest,
				RemoteDigest:   res.remoteDigest,
				LocalVersion:   res.item.localVersion,
				RemoteVersion:  remoteVersion,
				CheckedAt:      nowStr,
				ComposeProject: res.item.composeProject,
				HasUpdate:      res.hasUpdate,
				CheckMethod:    res.checkMethod,
			})
		}
	}

	utils.LogInfo("容器扫描比对检查结束。当前共发现 %d 个待升级容器。", updateCount)
	return nil
}

// ScanSingleContainer 扫描单个指定容器版本
func ScanSingleContainer(ctx context.Context, targetName string) (*UpdateCheckResult, error) {

	cli, err := NewLocalClient()
	if err != nil {
		return nil, err
	}
	defer cli.Close()

	inspect, err := cli.ContainerInspect(ctx, targetName)
	if err != nil {
		return nil, fmt.Errorf("无法获取容器 %s 详情: %w", targetName, err)
	}

	imageInspect, _, err := cli.ImageInspectWithRaw(ctx, inspect.Image)
	if err != nil {
		return nil, fmt.Errorf("无法获取镜像 %s 详情: %w", inspect.Config.Image, err)
	}

	composeProject := ""
	if inspect.Config.Labels != nil {
		composeProject = inspect.Config.Labels["com.docker.compose.project"]
	}

	resolvedImage, resolveErr := resolveCheckImageName(inspect.Config.Image, imageInspect)
	if resolveErr != nil {
		return nil, resolveErr
	}

	localVersion := ExtractSemanticVersion(imageInspect.Config.Labels, imageInspect.Config.Env, resolvedImage)
	locDigest, remDigest, remVersion, hasUpdate, cMethod, checkErr := checkImageUpdate(ctx, cli, resolvedImage, imageInspect)
	if checkErr != nil {
		return nil, checkErr
	}

	remoteVersion := remVersion
	nowStr := time.Now().Format("2006-01-02 15:04:05")
	logCheckResult(targetName, cMethod, locDigest, remDigest, localVersion, remoteVersion, hasUpdate)

	return &UpdateCheckResult{
		ContainerName:  targetName,
		Image:          resolvedImage,
		LocalDigest:    locDigest,
		RemoteDigest:   remDigest,
		LocalVersion:   localVersion,
		RemoteVersion:  remoteVersion,
		CheckedAt:      nowStr,
		ComposeProject: composeProject,
		HasUpdate:      hasUpdate,
		CheckMethod:    cMethod,
	}, nil
}

// GetRemoteTags 获取远端 Registry 镜像标签列表
func GetRemoteTags(ctx context.Context, imageName string) ([]string, error) {
	if _, err := name.ParseReference(imageName); err != nil {
		return nil, fmt.Errorf("解析镜像名称失败: %w", err)
	}

	candidateRefs := getCandidateReferences(imageName, nil)
	transport := getStandardTransport()

	var tags []string
	var lastErr error

	for _, cRef := range candidateRefs {
		subCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		candRepo := cRef.Context()
		auth := getGCRAuth(subCtx, candRepo.RegistryStr())

		tList, err := remote.List(candRepo, remote.WithAuth(auth), remote.WithContext(subCtx), remote.WithTransport(transport))
		cancel()
		if err == nil && len(tList) > 0 {
			tags = tList
			lastErr = nil
			break
		}
		if err != nil {
			lastErr = err
		}
	}

	if len(tags) == 0 && lastErr != nil {
		return nil, fmt.Errorf("获取远端标签列表失败: %w", lastErr)
	}

	var filtered []string
	for _, t := range tags {
		if t == "latest" || strings.Contains(t, "-dev") || strings.Contains(t, "-test") || strings.HasPrefix(t, "sha256-") {
			continue
		}
		filtered = append(filtered, t)
	}

	for i, j := 0, len(filtered)-1; i < j; i, j = i+1, j-1 {
		filtered[i], filtered[j] = filtered[j], filtered[i]
	}

	if len(filtered) > 20 {
		filtered = filtered[:20]
	}
	return filtered, nil
}
