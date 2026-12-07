package proxy

import (
	"bytes"
	"encoding/json"
	"github.com/gin-gonic/gin"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"openai-api-proxy/pkg/config"
	"openai-api-proxy/pkg/log"
	"strings"
)

type Proxy struct {
	upStreamUrl *url.URL
	upStream    *httputil.ReverseProxy
}

func NewProxy() *Proxy {
	cnf := config.GetConfig()
	upStreamUrl, err := url.Parse(strings.TrimSuffix(cnf.Chat.BaseURL, "/v1"))
	if err != nil {
		log.Fatal(err)
	}
	upStream := httputil.NewSingleHostReverseProxy(upStreamUrl)
	return &Proxy{
		upStreamUrl: upStreamUrl,
		upStream:    upStream,
	}
}

func (proxy *Proxy) ChatProxy(ctx *gin.Context) {
	if proxy.upStreamUrl.Hostname() == "api.deepseek.com" &&
		ctx.Request.Method == http.MethodPost && ctx.Request.URL.Path == "/v1/chat/completions" {
		var body map[string]json.RawMessage
		data, err := io.ReadAll(ctx.Request.Body)
		ctx.Request.Body.Close()
		if err != nil || json.Unmarshal(data, &body) != nil || body == nil {
			ctx.AbortWithStatusJSON(http.StatusBadRequest, gin.H{"error": "invalid chat request JSON"})
			return
		}
		body["thinking"] = json.RawMessage(`{"type":"disabled"}`)
		data, err = json.Marshal(body)
		if err != nil {
			ctx.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"error": "failed to encode chat request"})
			return
		}
		ctx.Request.Body = io.NopCloser(bytes.NewReader(data))
		ctx.Request.ContentLength = int64(len(data))
		ctx.Request.Header.Del("Content-Length")
	}
	ctx.Request.Host = proxy.upStreamUrl.Host
	proxy.upStream.ServeHTTP(ctx.Writer, ctx.Request)
}
