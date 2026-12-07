package compiler

import (
	"strings"

	"github.com/Gode-Ts/gode-compiler/internal/check"
	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// typedRouteMetadata lists the routes and mounts a checked gopress program
// registers at the top level, for gode_routes.json.
func typedRouteMetadata(files []*syntax.File, info *check.Info) string {
	routes := []gopressRouteMetadataRow{}
	var mounts []gopressMountMetadataRow
	lib := info.Lib.(*check.GopressLib)
	for _, f := range files {
		for _, s := range f.Stmts {
			es, ok := s.(*syntax.ExprStmt)
			if !ok {
				continue
			}
			call, ok := es.X.(*syntax.CallExpr)
			if !ok {
				continue
			}
			for call != nil {
				routes, mounts = metadataCall(call, info, lib, routes, mounts)
				call = receiverCall(call)
			}
		}
	}
	return formatRouteMetadata(routes, mounts)
}

// receiverCall returns the call a chained call is made on, as app.route(p)
// in app.route(p).get(h).
func receiverCall(call *syntax.CallExpr) *syntax.CallExpr {
	m, ok := call.Fn.(*syntax.MemberExpr)
	if !ok {
		return nil
	}
	inner, _ := m.X.(*syntax.CallExpr)
	return inner
}

func metadataCall(call *syntax.CallExpr, info *check.Info, lib *check.GopressLib, routes []gopressRouteMetadataRow, mounts []gopressMountMetadataRow) ([]gopressRouteMetadataRow, []gopressMountMetadataRow) {
	ci := info.Calls[call]
	m, ok := call.Fn.(*syntax.MemberExpr)
	if ci == nil || !ok {
		return routes, mounts
	}
	switch name := ci.Builtin; {
	case strings.HasPrefix(name, "route.") && len(call.Args) > 0:
		if path, ok := literalPath(call.Args[0]); ok {
			routes = append(routes, gopressRouteMetadataRow{Receiver: receiverName(m.X), Method: gopressHTTPMethod(strings.TrimPrefix(name, "route.")), Path: path})
		}
	case strings.HasPrefix(name, "chain."):
		route := receiverCall(call)
		for route != nil && info.Calls[route] != nil && info.Calls[route].Builtin != "route" {
			route = receiverCall(route)
		}
		if route == nil || len(route.Args) == 0 {
			break
		}
		if path, ok := literalPath(route.Args[0]); ok {
			rm := route.Fn.(*syntax.MemberExpr)
			routes = append(routes, gopressRouteMetadataRow{Receiver: receiverName(rm.X), Method: gopressHTTPMethod(strings.TrimPrefix(name, "chain.")), Path: path})
		}
	case name == "use" && len(call.Args) >= 2:
		path, ok := literalPath(call.Args[0])
		if !ok {
			break
		}
		for _, a := range call.Args[1:] {
			if h := lib.Handlers[a]; h != nil && h.Lib == "mount" {
				if id, ok := a.(*syntax.Ident); ok {
					mounts = append(mounts, gopressMountMetadataRow{Receiver: receiverName(m.X), Path: path, Target: id.Name})
				}
			}
		}
	}
	return routes, mounts
}

func receiverName(e syntax.Expr) string {
	if id, ok := e.(*syntax.Ident); ok {
		return id.Name
	}
	return ""
}

func literalPath(e syntax.Expr) (string, bool) {
	s, ok := e.(*syntax.StringLit)
	if !ok {
		return "", false
	}
	return s.Value, true
}
