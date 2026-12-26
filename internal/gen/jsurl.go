package gen

// godeJSURL gives a JavaScript runtime of goja URL and URLSearchParams,
// which it lacks, as Node and browsers have them: next-auth/react and
// others make URLs as they load. Go's net/url parses and resolves.
func init() {
	helperDefs["godeJSURL"] = helperDef{deps: []string{"godeJSIntl", "godeURLParts"}, imports: []string{"github.com/dop251/goja"}, code: `
// godeJSURLInstall sets URL and URLSearchParams on vm, and Intl.
func godeJSURLInstall(vm *goja.Runtime) error {
	vm.Set("__godeURLParse", func(input string, base goja.Value) map[string]any {
		u, err := godeJSURLParse(input, base)
		if err != nil {
			panic(vm.NewTypeError("Invalid URL: " + input))
		}
		return u
	})
	if _, err := vm.RunScript("gode_url.js", godeJSURLShim); err != nil {
		return err
	}
	return godeJSIntlInstall(vm)
}

// godeJSURLParse is godeURLParts of the base JavaScript gave, if any.
func godeJSURLParse(input string, base goja.Value) (map[string]any, error) {
	if base != nil && !goja.IsUndefined(base) && !goja.IsNull(base) {
		return godeURLParts(input, base.String(), true)
	}
	return godeURLParts(input, "", false)
}
`}
	// godeURLParts and godeJSURLShim give a JavaScript runtime, of any
	// engine, URL and URLSearchParams.
	helperDefs["godeURLParts"] = helperDef{imports: []string{"net/url", "strings"}, code: `
// godeURLParts is the parts of input, resolved against base when hasBase,
// as a URL names them; an error for what is not an absolute URL.
func godeURLParts(input, base string, hasBase bool) (map[string]any, error) {
	input = strings.TrimSpace(input)
	u, err := url.Parse(input)
	if err != nil {
		return nil, err
	}
	if hasBase {
		b, err := url.Parse(base)
		if err != nil || b.Scheme == "" {
			return nil, url.InvalidHostError(base)
		}
		u = b.ResolveReference(u)
	}
	if u.Scheme == "" {
		return nil, url.InvalidHostError(input)
	}
	scheme := strings.ToLower(u.Scheme)
	special := scheme == "http" || scheme == "https" || scheme == "ws" || scheme == "wss" || scheme == "ftp" || scheme == "file"
	host := strings.ToLower(u.Host)
	port := u.Port()
	if (scheme == "http" || scheme == "ws") && port == "80" || (scheme == "https" || scheme == "wss") && port == "443" || scheme == "ftp" && port == "21" {
		host, port = strings.TrimSuffix(host, ":"+port), ""
	}
	path := u.EscapedPath()
	if u.Opaque != "" {
		path = u.Opaque
	}
	if path == "" && special {
		path = "/"
	}
	search := ""
	if u.RawQuery != "" || u.ForceQuery {
		search = "?" + u.RawQuery
	}
	hash := ""
	if u.Fragment != "" {
		hash = "#" + u.EscapedFragment()
	}
	user, pass := "", ""
	if u.User != nil {
		user = u.User.Username()
		pass, _ = u.User.Password()
	}
	origin := "null"
	if special && scheme != "file" {
		origin = scheme + "://" + host
	}
	return map[string]any{
		"protocol": scheme + ":", "username": user, "password": pass, "host": host,
		"hostname": strings.ToLower(u.Hostname()), "port": port, "pathname": path,
		"search": search, "hash": hash, "origin": origin, "special": special,
	}, nil
}

const godeJSURLShim = ` + "`" + `(function () {
  var g = globalThis, parse = g.__godeURLParse;
  delete g.__godeURLParse;
  if (typeof g.URL === "function") return;
  function enc(s) {
    return encodeURIComponent(s).replace(/%20/g, "+").replace(/[!'()~]/g, function (c) {
      return "%" + c.charCodeAt(0).toString(16).toUpperCase();
    });
  }
  function dec(s) {
    try { return decodeURIComponent(s.replace(/\+/g, " ")); } catch (e) { return s; }
  }
  function URLSearchParams(init) {
    this._list = [];
    this._url = null;
    if (init == null) return;
    if (typeof init === "object" && typeof init[Symbol.iterator] === "function") {
      for (var p of init) this._list.push([String(p[0]), String(p[1])]);
    } else if (typeof init === "object") {
      for (var k of Object.keys(init)) this._list.push([k, String(init[k])]);
    } else {
      var s = String(init);
      if (s.charAt(0) === "?") s = s.slice(1);
      for (var part of s.split("&")) {
        if (part === "") continue;
        var i = part.indexOf("=");
        this._list.push(i < 0 ? [dec(part), ""] : [dec(part.slice(0, i)), dec(part.slice(i + 1))]);
      }
    }
  }
  var P = URLSearchParams.prototype;
  P._update = function () {
    if (this._url) { var s = this.toString(); this._url._parts.search = s ? "?" + s : ""; }
  };
  P.append = function (k, v) { this._list.push([String(k), String(v)]); this._update(); };
  P.delete = function (k) { k = String(k); this._list = this._list.filter(function (e) { return e[0] !== k; }); this._update(); };
  P.get = function (k) { k = String(k); for (var e of this._list) if (e[0] === k) return e[1]; return null; };
  P.getAll = function (k) { k = String(k); return this._list.filter(function (e) { return e[0] === k; }).map(function (e) { return e[1]; }); };
  P.has = function (k) { return this.get(k) !== null; };
  P.set = function (k, v) {
    k = String(k); v = String(v);
    var i = this._list.findIndex(function (e) { return e[0] === k; });
    if (i < 0) this._list.push([k, v]);
    else { this._list[i][1] = v; this._list = this._list.filter(function (e, j) { return j <= i || e[0] !== k; }); }
    this._update();
  };
  P.sort = function () { this._list.sort(function (a, b) { return a[0] < b[0] ? -1 : a[0] > b[0] ? 1 : 0; }); this._update(); };
  P.forEach = function (fn, self) { for (var e of this._list.slice()) fn.call(self, e[1], e[0], this); };
  P.keys = function () { return this._list.map(function (e) { return e[0]; })[Symbol.iterator](); };
  P.values = function () { return this._list.map(function (e) { return e[1]; })[Symbol.iterator](); };
  P.entries = function () { return this._list.map(function (e) { return [e[0], e[1]]; })[Symbol.iterator](); };
  P[Symbol.iterator] = P.entries;
  P.toString = function () { return this._list.map(function (e) { return enc(e[0]) + "=" + enc(e[1]); }).join("&"); };
  Object.defineProperty(P, "size", { get: function () { return this._list.length; } });

  function URL(input, base) {
    if (!(this instanceof URL)) throw new TypeError("Constructor URL requires 'new'");
    this._parts = parse(String(input instanceof URL ? input.href : input), base instanceof URL ? base.href : base);
    this._params = new URLSearchParams(this._parts.search);
    this._params._url = this;
  }
  var U = URL.prototype;
  function part(name, set) {
    Object.defineProperty(U, name, {
      get: function () { return this._parts[name]; },
      set: set || function (v) { this._parts[name] = String(v); },
      enumerable: true,
    });
  }
  ["protocol", "username", "password", "hostname", "port", "hash"].forEach(function (n) { part(n); });
  part("host", function (v) {
    v = String(v); var i = v.lastIndexOf(":");
    this._parts.host = v;
    this._parts.hostname = i > 0 ? v.slice(0, i) : v;
    this._parts.port = i > 0 ? v.slice(i + 1) : "";
  });
  part("pathname", function (v) { v = String(v); this._parts.pathname = this._parts.special && v.charAt(0) !== "/" ? "/" + v : v; });
  part("search", function (v) {
    v = String(v); this._parts.search = v === "" || v === "?" ? "" : v.charAt(0) === "?" ? v : "?" + v;
    var p = new URLSearchParams(this._parts.search); this._params._list = p._list;
  });
  Object.defineProperty(U, "origin", { get: function () { return this._parts.origin; }, enumerable: true });
  Object.defineProperty(U, "searchParams", { get: function () { return this._params; }, enumerable: true });
  Object.defineProperty(U, "href", {
    get: function () {
      var p = this._parts, auth = p.username ? p.username + (p.password ? ":" + p.password : "") + "@" : "";
      var host = p.port && p.host.indexOf(":") < 0 ? p.host + ":" + p.port : p.host;
      var slashes = p.special || host ? "//" : "";
      return p.protocol + slashes + auth + host + p.pathname + p.search + p.hash;
    },
    set: function (v) { var u = new URL(v); this._parts = u._parts; this._params._list = u._params._list; },
    enumerable: true,
  });
  U.toString = function () { return this.href; };
  U.toJSON = function () { return this.href; };
  URL.canParse = function (input, base) { try { new URL(input, base); return true; } catch (e) { return false; } };
  g.URL = URL;
  g.URLSearchParams = URLSearchParams;
})();` + "`" + `
`}
}
