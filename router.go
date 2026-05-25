package main

import (
	"net/http"
	"strings"
)

type HandlerFunc func(http.ResponseWriter, *http.Request, map[string]string)

type route struct {
	method  string
	pattern string
	handler HandlerFunc
}

type Router struct {
	routes []route
}

func NewRouter() *Router {
	return &Router{routes: []route{}}
}

func (r *Router) Handle(method, pattern string, handler HandlerFunc) {
	r.routes = append(r.routes, route{
		method:  method,
		pattern: pattern,
		handler: handler,
	})
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	for _, rt := range r.routes {
		if rt.method != req.Method {
			continue
		}
		params, ok := match(rt.pattern, req.URL.Path)
		if !ok {
			continue
		}
		rt.handler(w, req, params)
		return
	}
	http.NotFound(w, req)
}

func match(pattern, path string) (map[string]string, bool) {
	pattern = strings.Trim(pattern, "/")
	path = strings.Trim(path, "/")
	pParts := strings.Split(pattern, "/")
	uParts := strings.Split(path, "/")

	if pattern == "" && path == "" {
		return map[string]string{}, true
	}
	if len(pParts) != len(uParts) {
		return nil, false
	}

	params := make(map[string]string)
	for i, part := range pParts {
		if strings.HasPrefix(part, "{") && strings.HasSuffix(part, "}") {
			key := strings.TrimSuffix(strings.TrimPrefix(part, "{"), "}")
			params[key] = uParts[i]
			continue
		}
		if part != uParts[i] {
			return nil, false
		}
	}
	return params, true
}
