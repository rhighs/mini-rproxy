package pluginapi

import (
	"net/http"
)

type Phase int

const (
	PhaseRequest Phase = iota
	PhaseResponse
)

type Context struct {
	Phase    Phase
	Request  *http.Request
	Response *http.Response
	Values   map[string]any
}

type Plugin interface {
	Name() string
	Init()
	Handle(ctx *Context) error
}
