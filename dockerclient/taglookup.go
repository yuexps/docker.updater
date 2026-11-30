package dockerclient

import (
	"context"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// versionTagRegexp 只认「像版本号」的 tag：1.2.3 / v1.2.3 / 1.2.3-rc1，排除 latest、amd64-latest 这类
var versionTagRegexp = regexp.MustCompile(`^v?\d+(?:\.\d+){1,3}(?:-[0-9A-Za-z][0-9A-Za-z.]*)?$`)

// commitTagRegexp 匹配 CI 打的提交号短哈希 tag（如 sha-0662608）。
// 有些自建镜像从不发版本号 tag，只打这个，可读性仍远好于 sha256 摘要。
var commitTagRegexp = regexp.MustCompile(`^sha-[0-9a-f]{7,40}$`)

// 单次反查最多比对多少个 tag（按版本号降序取前 N，防止 500+ tag 的仓库把扫描拖死）
const tagLookupMaxCandidates = 20

// LookupVersionByTag 用本地镜像的 manifest digest，去源端反查「哪个 tag 指向同一个 digest」，
// 把那个 tag 当版本号。这是镜像本身没写 version label 时的最后一级兜底。
//
// 前提：该镜像源必须真的代理 /v2/<repo>/tags/list。
// 实测（飞牛 OS x86，应用同款 go-containerregistry 代码）：docker.1ms.run、hub.rat.dev 支持；
// docker.m.daocloud.io 会 403 / 返回空。
//
// 成本：1 次 tags/list + 最多 20 次并发 HEAD，通常 0.5~1.5 秒；建议调用方按 digest 缓存结果。
func LookupVersionByTag(ctx context.Context, imageName, manifestDigest string, extraMirrors []string) string {
	want := strings.TrimPrefix(strings.TrimSpace(manifestDigest), "sha256:")
	if want == "" {
		return ""
	}

	refs := getCandidateReferences(imageName, extraMirrors)
	transport := getStandardTransport()

	for _, cRef := range refs {
		repo := cRef.Context()

		listCtx, cancel := context.WithTimeout(ctx, 8*time.Second)
		tags, err := remote.List(repo,
			remote.WithAuth(getGCRAuth(listCtx, repo.RegistryStr())),
			remote.WithContext(listCtx),
			remote.WithTransport(transport))
		cancel()
		if err != nil || len(tags) == 0 {
			continue
		}

		candidates := pickVersionTags(tags, tagLookupMaxCandidates)
		if len(candidates) == 0 {
			continue
		}

		var wg sync.WaitGroup
		var mu sync.Mutex
		found := ""
		for _, tag := range candidates {
			wg.Add(1)
			go func(t string) {
				defer wg.Done()
				hctx, hcancel := context.WithTimeout(ctx, 6*time.Second)
				defer hcancel()
				desc, hErr := remote.Head(repo.Tag(t),
					remote.WithAuth(getGCRAuth(hctx, repo.RegistryStr())),
					remote.WithContext(hctx),
					remote.WithTransport(transport))
				if hErr != nil || desc == nil {
					return
				}
				if strings.TrimPrefix(desc.Digest.String(), "sha256:") == want {
					mu.Lock()
					if found == "" {
						found = t
					}
					mu.Unlock()
				}
			}(tag)
		}
		wg.Wait()

		if found != "" {
			return strings.TrimPrefix(found, "v")
		}
	}
	return ""
}

// pickVersionTags 过滤出版本形 tag，按版本号从新到旧排序，取前 limit 个
func pickVersionTags(tags []string, limit int) []string {
	var picked []string
	for _, t := range tags {
		if versionTagRegexp.MatchString(t) {
			picked = append(picked, t)
		}
	}
	if len(picked) > 0 {
		sort.Slice(picked, func(i, j int) bool {
			return CompareSemver(strings.TrimPrefix(picked[i], "v"), strings.TrimPrefix(picked[j], "v")) > 0
		})
		if len(picked) > limit {
			picked = picked[:limit]
		}
		return picked
	}

	// 没有版本号 tag 时退回提交号短哈希
	var commits []string
	for _, t := range tags {
		if commitTagRegexp.MatchString(t) {
			commits = append(commits, t)
		}
	}
	if len(commits) > limit {
		commits = commits[:limit]
	}
	return commits
}

// ---- 结果缓存：digest 是内容哈希，同一 digest 的版本号不会变，缓存不会读旧 ----

// TagLookupEnabled 由上层按设置项开关赋值（默认开）
var TagLookupEnabled = true

var tagVersionCache = struct {
	sync.RWMutex
	m map[string]tagCacheEntry
}{m: make(map[string]tagCacheEntry)}

type tagCacheEntry struct {
	ver string
	at  time.Time
}

const tagVersionCacheTTL = 7 * 24 * time.Hour

// LookupVersionByTagCached 带缓存的版本反查；同一 digest 只查一次
func LookupVersionByTagCached(ctx context.Context, imageName, manifestDigest string, extraMirrors []string) string {
	key := strings.TrimPrefix(strings.TrimSpace(manifestDigest), "sha256:")
	if key == "" {
		return ""
	}

	tagVersionCache.RLock()
	entry, hit := tagVersionCache.m[key]
	tagVersionCache.RUnlock()
	if hit && time.Since(entry.at) < tagVersionCacheTTL {
		return entry.ver
	}

	ver := LookupVersionByTag(ctx, imageName, manifestDigest, extraMirrors)

	tagVersionCache.Lock()
	tagVersionCache.m[key] = tagCacheEntry{ver: ver, at: time.Now()}
	tagVersionCache.Unlock()
	return ver
}
