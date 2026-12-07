package dockerclient

import (
	"net/url"
	"strings"

	"github.com/google/go-containerregistry/pkg/name"
)

// 发布页链接模式（设置项 source_link_mode）
const (
	SourceModeRelease  = "release"  // 发布页 Releases（默认）
	SourceModeRepo     = "repo"     // 源码仓库主页
	SourceModeRegistry = "registry" // 镜像仓库页（Docker Hub / Quay）
	SourceModeOfficial = "official" // 官网 / 文档
)

// repoLabelKeys 指向源码仓库的 label，按可信度排序
var repoLabelKeys = []string{
	"org.opencontainers.image.source",
	"org.label-schema.vcs-url",
}

// officialLabelKeys 指向官网/文档的 label，最后回退到源码仓库
var officialLabelKeys = []string{
	"org.opencontainers.image.documentation",
	"org.opencontainers.image.url",
	"org.opencontainers.image.source",
	"org.label-schema.vcs-url",
}

// ExtractSourceURL 按指定模式解析镜像原始发布页地址
func ExtractSourceURL(labels map[string]string, imageName, mode string) string {
	if mode == "" {
		mode = SourceModeRelease
	}

	// 按 registry 推导出的镜像仓库页，作为所有模式的兜底
	registryURL := DeriveSourceURL(imageName)
	if mode == SourceModeRegistry {
		return registryURL
	}

	keys := repoLabelKeys
	if mode == SourceModeOfficial {
		keys = officialLabelKeys
	}

	target := firstLabelURL(labels, keys)
	if target == "" {
		return registryURL
	}
	if mode == SourceModeRelease {
		return toReleasePage(target)
	}
	return target
}

// firstLabelURL 取第一个能规范化为 http(s) 地址的 label
func firstLabelURL(labels map[string]string, keys []string) string {
	for _, key := range keys {
		val, ok := labels[key]
		if !ok {
			continue
		}
		if u := normalizeSourceURL(val); u != "" {
			return u
		}
	}
	return ""
}

// toReleasePage 把仓库地址转成 Releases 页；无 releases 概念的站原样返回
func toReleasePage(raw string) string {
	u := strings.TrimSuffix(raw, "/")
	parsed, err := url.Parse(u)
	if err != nil || parsed.Host == "" {
		return u
	}
	if strings.HasSuffix(parsed.Path, "/releases") {
		return u
	}
	switch parsed.Host {
	case "github.com", "gitee.com", "codeberg.org":
		return u + "/releases"
	case "gitlab.com":
		return u + "/-/releases"
	}
	return u
}

// normalizeSourceURL 把 label 值规范成可直达的 http(s) 地址
func normalizeSourceURL(raw string) string {
	u := strings.TrimSpace(raw)
	if u == "" {
		return ""
	}
	u = strings.TrimSuffix(u, "/")
	if strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		return u
	}
	// git+ssh、ssh、git:// 等协议浏览器不能直达，丢弃
	if strings.Contains(u, "://") {
		return ""
	}
	// 形如 github.com/foo/bar 的无协议写法补全
	if strings.Contains(u, ".") && !strings.Contains(u, " ") {
		return "https://" + u
	}
	return ""
}

// DeriveSourceURL 按 registry 约定推导镜像仓库页，无法确定时返回空串（前端据此隐藏按钮）
func DeriveSourceURL(imageName string) string {
	ref, err := name.ParseReference(imageName)
	if err != nil {
		return ""
	}
	reg := ref.Context().RegistryStr()
	repo := ref.Context().RepositoryStr()

	switch reg {
	case "index.docker.io", "docker.io", "registry-1.docker.io":
		repo = strings.TrimPrefix(repo, "library/")
		// 官方镜像挂在 _ 下，用户镜像挂在 /r/ 下
		if strings.Contains(repo, "/") {
			return "https://hub.docker.com/r/" + repo
		}
		return "https://hub.docker.com/_/" + repo
	case "ghcr.io":
		return "https://github.com/" + repo
	case "quay.io":
		return "https://quay.io/repository/" + repo
	case "lscr.io":
		// linuxserver 自有 registry，仓库在 github.com/linuxserver/docker-<name>
		parts := strings.Split(repo, "/")
		if len(parts) == 2 && parts[0] == "linuxserver" {
			return "https://github.com/linuxserver/docker-" + parts[1]
		}
		return ""
	}
	return ""
}
