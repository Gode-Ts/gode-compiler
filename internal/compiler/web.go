package compiler

import (
	"reflect"

	"github.com/Gode-Ts/gode-compiler/internal/syntax"
)

// webNames are the Web API's globals that gode's Next.js library
// declares, which any program may use.
var webNames = map[string]bool{"Request": true, "Response": true, "Headers": true, "URL": true, "URLSearchParams": true, "FormData": true, "fetch": true, "AbortSignal": true, "AbortController": true, "DOMException": true, "AddEventListenerOptions": true, "Blob": true, "File": true, "FormDataEntryValue": true,
	"Uint8Array": true, "TextEncoder": true, "TextDecoder": true, "ReadableStream": true, "ReadableStreamDefaultController": true, "UnderlyingDefaultSource": true, "UnderlyingSource": true,
	"TransformStream": true, "TransformStreamDefaultController": true, "Transformer": true,
	"ArrayBuffer": true, "Uint32Array": true, "btoa": true, "atob": true}

// usesWeb reports whether a program that is not a Next.js app uses the
// Web API (new Response(body, init), a Request parameter, new URL(...)),
// which none of its files declares or imports: it is given gode's.
func usesWeb(files []*syntax.File) bool {
	used := false
	for _, f := range files {
		for _, imp := range f.Imports {
			if webNames[imp.Default] || webNames[imp.Namespace] {
				return false
			}
			for _, l := range imp.Locals {
				if webNames[l] {
					return false
				}
			}
		}
		for _, cd := range f.Classes {
			if webNames[cd.Name] {
				return false
			}
		}
		for _, td := range f.Types {
			if webNames[td.Name] {
				return false
			}
		}
		if !used {
			used = namesWeb(reflect.ValueOf(f))
		}
	}
	return used
}

// namesWeb reports whether a node under v names a Web API global: as a
// type, by new, or as a value (Response.json).
func namesWeb(v reflect.Value) bool {
	switch v.Kind() {
	case reflect.Interface, reflect.Pointer:
		if v.IsNil() {
			return false
		}
		switch n := v.Interface().(type) {
		case *syntax.TypeExpr:
			if n.Kind == syntax.TypeName && webNames[n.Name] {
				return true
			}
		case *syntax.NewExpr:
			if webNames[n.Name] {
				return true
			}
		case *syntax.Ident:
			if webNames[n.Name] {
				return true
			}
		case *syntax.MemberExpr:
			// globalThis.crypto, globalThis.btoa, crypto.getRandomValues
			// and crypto.subtle: Web Crypto.
			if id, ok := n.X.(*syntax.Ident); ok && id.Name == "globalThis" && (n.Name == "crypto" || webNames[n.Name]) {
				return true
			}
			if id, ok := n.X.(*syntax.Ident); ok && id.Name == "crypto" && (n.Name == "getRandomValues" || n.Name == "subtle") {
				return true
			}
		}
		return namesWeb(v.Elem())
	case reflect.Struct:
		for i := 0; i < v.NumField(); i++ {
			if v.Type().Field(i).IsExported() && namesWeb(v.Field(i)) {
				return true
			}
		}
	case reflect.Slice:
		for i := 0; i < v.Len(); i++ {
			if namesWeb(v.Index(i)) {
				return true
			}
		}
	}
	return false
}
