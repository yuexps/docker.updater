package dockerclient

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
)

// MirrorProbeResult 单个镜像加速源的连通性探测结果
type MirrorProbeResult struct {
	URL       string `json:"url"`
	OK        bool   `json:"ok"`
	LatencyMS int64  `json:"latency_ms"`
	Error     string `json:"error"`
}

// 探测用的靶子镜像：只取 manifest，不拉层，开销很小。
// 分开选是因为 DockerHub 源不代理 ghcr，反之亦然。
var mirrorProbeTargets = map[string][2]string{
	"dockerhub": {"library/hello-world", "latest"},
	"ghcr":      {"immich-app/immich-server", "release"},
}

// ProbeMirror 探测单个镜像源是否真能拉到清单。
// 只发一次 HEAD（清单索引），失败即判定不可用；带 docker UA 以免被 403。
// 超时压到 6 秒：点到通的源通常 <5s，卡住的源不该让用户干等。
func ProbeMirror(ctx context.Context, host, kind string) MirrorProbeResult {
	target, ok := mirrorProbeTargets[kind]
	if !ok {
		target = mirrorProbeTargets["dockerhub"]
	}

	host = strings.TrimSpace(strings.TrimSuffix(host, "/"))
	res := MirrorProbeResult{URL: host}
	if host == "" {
		res.Error = "地址为空"
		return res
	}

	// name.ParseReference 不认 URL scheme：带上 "https://" 会把 registry 解析成 "https:"，
	// 于是每个源都报「域名解析失败」。这里剥掉 scheme，只把 http 记成 insecure。
	insecure := false
	switch {
	case strings.HasPrefix(host, "http://"):
		insecure = true
		host = strings.TrimPrefix(host, "http://")
	case strings.HasPrefix(host, "https://"):
		host = strings.TrimPrefix(host, "https://")
	}
	host = strings.TrimSuffix(host, "/")
	if host == "" {
		res.Error = "地址格式无效"
		return res
	}

	start := time.Now()
	subCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	nameOpts := []name.Option{}
	if insecure {
		nameOpts = append(nameOpts, name.Insecure)
	}
	ref, err := name.ParseReference(host+"/"+target[0]+":"+target[1], nameOpts...)
	if err != nil {
		res.Error = "地址格式无效"
		return res
	}

	if _, err := remote.Head(ref,
		remote.WithAuth(getGCRAuth(subCtx, ref.Context().RegistryStr())),
		remote.WithTransport(getStandardTransport()),
		remote.WithContext(subCtx),
	); err != nil {
		res.LatencyMS = time.Since(start).Milliseconds()
		res.Error = shortenProbeError(err)
		return res
	}

	res.OK = true
	res.LatencyMS = time.Since(start).Milliseconds()
	return res
}

// ProbeMirrors 并发探测一批镜像源，返回顺序与入参一致。
func ProbeMirrors(ctx context.Context, urls []string, kind string) []MirrorProbeResult {
	results := make([]MirrorProbeResult, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(idx int, url string) {
			defer wg.Done()
			results[idx] = ProbeMirror(ctx, url, kind)
		}(i, u)
	}
	wg.Wait()
	return results
}

func shortenProbeError(err error) string {
	msg := err.Error()
	switch {
	case strings.Contains(msg, "401"):
		return "需要认证（401）"
	case strings.Contains(msg, "403"):
		return "被拒绝（403）"
	case strings.Contains(msg, "404"):
		return "找不到测试镜像（404）"
	case strings.Contains(msg, "429"):
		return "限流（429）"
	case strings.Contains(msg, "timeout") || strings.Contains(msg, "deadline exceeded"):
		return "超时"
	case strings.Contains(msg, "no such host"):
		return "域名解析失败"
	}
	if len(msg) > 80 {
		msg = msg[:80] + "…"
	}
	return msg
}

