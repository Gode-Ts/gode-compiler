package gen

// godeJSIntl gives a JavaScript runtime of goja the Intl it lacks, for the
// code that reaches for it as it loads and renders, as react-aria's
// default locale: DateTimeFormat, NumberFormat, PluralRules, Collator and
// ListFormat, which format as Node does for English and Spanish in the
// cases they cover, the time zone Go's. Intl.Locale is left out, as code
// tests for it.
func init() {
	helperDefs["godeJSIntl"] = helperDef{imports: []string{"os", "time", "github.com/dop251/goja"}, code: `
// godeJSIntlInstall sets Intl on vm.
func godeJSIntlInstall(vm *goja.Runtime) error {
	zone := os.Getenv("TZ")
	if zone == "" {
		zone = time.Local.String()
	}
	if zone == "" || zone == "Local" {
		zone = "UTC"
	}
	vm.Set("__godeTimeZone", zone)
	vm.Set("__godeZoneOffset", func(ms float64, name string) float64 {
		loc, err := time.LoadLocation(name)
		if err != nil {
			return 0
		}
		_, off := time.UnixMilli(int64(ms)).In(loc).Zone()
		return float64(off) / 60
	})
	_, err := vm.RunScript("gode_intl.js", godeJSIntlShim)
	return err
}

const godeJSIntlShim = ` + "`" + `(function () {
  var g = globalThis, defaultZone = g.__godeTimeZone, zoneOffset = g.__godeZoneOffset;
  delete g.__godeTimeZone;
  delete g.__godeZoneOffset;
  if (typeof g.Intl === "object") return;
  function pick(locales) {
    var l = Array.isArray(locales) ? locales[0] : locales;
    return typeof l === "string" && l ? l : "en-US";
  }
  function lang(locale) { return locale.split("-")[0].toLowerCase(); }
  function supported(locales) { return (Array.isArray(locales) ? locales : locales ? [locales] : []).map(String); }
  var MONTHS = {
    en: ["January", "February", "March", "April", "May", "June", "July", "August", "September", "October", "November", "December"],
    es: ["enero", "febrero", "marzo", "abril", "mayo", "junio", "julio", "agosto", "septiembre", "octubre", "noviembre", "diciembre"],
  };
  var DAYS = {
    en: ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"],
    es: ["domingo", "lunes", "martes", "miércoles", "jueves", "viernes", "sábado"],
  };
  function two(n) { return n < 10 ? "0" + n : String(n); }

  function NumberFormat(locales, options) {
    if (!(this instanceof NumberFormat)) return new NumberFormat(locales, options);
    this._locale = pick(locales);
    this._o = options || {};
  }
  NumberFormat.prototype.resolvedOptions = function () {
    var o = this._o;
    return { locale: this._locale, numberingSystem: "latn", style: o.style || "decimal", currency: o.currency,
      minimumIntegerDigits: 1, minimumFractionDigits: o.minimumFractionDigits === undefined ? 0 : o.minimumFractionDigits,
      maximumFractionDigits: o.maximumFractionDigits === undefined ? 3 : o.maximumFractionDigits, useGrouping: o.useGrouping !== false };
  };
  NumberFormat.prototype.format = function (n) {
    n = Number(n);
    if (!isFinite(n)) return isNaN(n) ? "NaN" : (n < 0 ? "-∞" : "∞");
    var o = this._o, es = lang(this._locale) === "es";
    var pct = o.style === "percent";
    if (pct) n = n * 100;
    var min = o.minimumFractionDigits, max = o.maximumFractionDigits;
    if (o.style === "currency") { if (min === undefined) min = 2; if (max === undefined) max = Math.max(min, 2); }
    if (min === undefined) min = 0;
    if (max === undefined) max = pct ? Math.max(min, 0) : Math.max(min, 3);
    var neg = n < 0, s = Math.abs(n).toFixed(max);
    if (max > min) { s = s.replace(new RegExp("0{1," + (max - min) + "}$"), ""); s = s.replace(/\.$/, ""); }
    var parts = s.split("."), int = parts[0], frac = parts[1];
    var group = es ? "." : ",", dot = es ? "," : ".";
    if (o.useGrouping !== false && !(es && int.length <= 4)) int = int.replace(/\B(?=(\d{3})+(?!\d))/g, group);
    var out = int + (frac ? dot + frac : "");
    if (pct) out += es ? "\u00a0%" : "%";
    if (o.style === "currency") {
      var sym = { USD: "$", EUR: "€", GBP: "£", MXN: "$", ARS: "$", CUP: "$" }[o.currency] || o.currency;
      out = es ? out + "\u00a0" + (o.currency === "USD" ? "US$" : sym) : sym + out;
    }
    return (neg ? "-" : "") + out;
  };
  NumberFormat.prototype.formatToParts = function (n) { return [{ type: "integer", value: this.format(n) }]; };
  NumberFormat.supportedLocalesOf = supported;

  function DateTimeFormat(locales, options) {
    if (!(this instanceof DateTimeFormat)) return new DateTimeFormat(locales, options);
    this._locale = pick(locales);
    this._o = options || {};
    this._zone = this._o.timeZone || defaultZone;
  }
  DateTimeFormat.prototype.resolvedOptions = function () {
    var o = this._o;
    return { locale: this._locale, calendar: "gregory", numberingSystem: "latn", timeZone: this._zone,
      hourCycle: o.hourCycle || (o.hour12 === false ? "h23" : lang(this._locale) === "es" ? "h23" : "h12"),
      hour12: o.hour12, year: o.year, month: o.month, day: o.day, weekday: o.weekday, hour: o.hour, minute: o.minute, second: o.second };
  };
  DateTimeFormat.prototype._fields = function (d) {
    var ms = d === undefined ? Date.now() : Number(d instanceof Date ? d.getTime() : d);
    var t = new Date(ms + zoneOffset(ms, this._zone) * 60000);
    return { y: t.getUTCFullYear(), m: t.getUTCMonth(), d: t.getUTCDate(), w: t.getUTCDay(), h: t.getUTCHours(), mi: t.getUTCMinutes(), s: t.getUTCSeconds() };
  };
  DateTimeFormat.prototype.formatToParts = function (date) {
    var f = this._fields(date), o = this._o, l = lang(this._locale) === "es" ? "es" : "en", parts = [];
    var anyDate = o.year || o.month || o.day || o.weekday, anyTime = o.hour || o.minute || o.second;
    if (!anyDate && !anyTime && !o.dateStyle && !o.timeStyle) o = { year: "numeric", month: "numeric", day: "numeric" };
    if (o.dateStyle) o = { year: "numeric", month: o.dateStyle === "short" ? "numeric" : "long", day: "numeric", weekday: o.dateStyle === "full" ? "long" : undefined };
    function lit(v) { parts.push({ type: "literal", value: v }); }
    if (o.weekday) { parts.push({ type: "weekday", value: o.weekday === "long" ? DAYS[l][f.w] : DAYS[l][f.w].slice(0, 3) }); lit(", "); }
    var mName = o.month === "long" ? MONTHS[l][f.m] : o.month === "short" ? MONTHS[l][f.m].slice(0, 3) : null;
    var day = o.day === "2-digit" ? two(f.d) : String(f.d), mon = o.month === "2-digit" ? two(f.m + 1) : String(f.m + 1);
    if (mName) {
      if (l === "es") {
        var de = o.month === "long" ? " de " : " ";
        if (o.day) { parts.push({ type: "day", value: day }); lit(de); }
        parts.push({ type: "month", value: mName });
        if (o.year) { lit(de); parts.push({ type: "year", value: String(f.y) }); }
      }
      else { parts.push({ type: "month", value: mName }); if (o.day) { lit(" "); parts.push({ type: "day", value: day }); } if (o.year) { lit(o.day ? ", " : " "); parts.push({ type: "year", value: String(f.y) }); } }
    } else if (o.month || o.day || o.year) {
      var seq = l === "es" ? [["day", day, o.day], ["month", mon, o.month], ["year", String(f.y), o.year]] : [["month", mon, o.month], ["day", day, o.day], ["year", String(f.y), o.year]];
      var first = true;
      seq.forEach(function (p) { if (!p[2]) return; if (!first) lit("/"); parts.push({ type: p[0], value: p[1] }); first = false; });
    }
    if (o.hour || o.minute || o.timeStyle) {
      if (parts.length) lit(l === "es" ? ", " : ", ");
      var h12 = o.hour12 !== undefined ? o.hour12 : l === "en", h = h12 ? (f.h % 12 || 12) : f.h;
      parts.push({ type: "hour", value: h12 && o.hour !== "2-digit" ? String(h) : two(h) });
      lit(":"); parts.push({ type: "minute", value: two(f.mi) });
      if (o.second || o.timeStyle === "medium") { lit(":"); parts.push({ type: "second", value: two(f.s) }); }
      if (h12) { lit(" "); parts.push({ type: "dayPeriod", value: f.h < 12 ? "AM" : "PM" }); }
    }
    return parts;
  };
  DateTimeFormat.prototype.format = function (date) { return this.formatToParts(date).map(function (p) { return p.value; }).join(""); };
  DateTimeFormat.prototype.formatRange = function (a, b) { return this.format(a) + " – " + this.format(b); };
  DateTimeFormat.supportedLocalesOf = supported;

  function PluralRules(locales, options) {
    if (!(this instanceof PluralRules)) throw new TypeError("Constructor Intl.PluralRules requires 'new'");
    this._locale = pick(locales);
    this._o = options || {};
  }
  PluralRules.prototype.select = function (n) {
    n = Number(n);
    if (this._o.type === "ordinal") {
      if (lang(this._locale) !== "en") return "other";
      var m10 = n % 10, m100 = n % 100;
      return m10 === 1 && m100 !== 11 ? "one" : m10 === 2 && m100 !== 12 ? "two" : m10 === 3 && m100 !== 13 ? "few" : "other";
    }
    return n === 1 ? "one" : "other";
  };
  PluralRules.prototype.resolvedOptions = function () { return { locale: this._locale, type: this._o.type || "cardinal", pluralCategories: ["one", "other"] }; };
  PluralRules.supportedLocalesOf = supported;

  function Collator(locales, options) {
    if (!(this instanceof Collator)) return new Collator(locales, options);
    this._locale = pick(locales);
    this._o = options || {};
    var self = this;
    this.compare = function (a, b) {
      a = String(a); b = String(b);
      if (self._o.sensitivity === "base" || self._o.sensitivity === "accent") { a = a.toLowerCase(); b = b.toLowerCase(); }
      if (self._o.numeric) {
        var na = Number(a), nb = Number(b);
        if (!isNaN(na) && !isNaN(nb)) return na < nb ? -1 : na > nb ? 1 : 0;
      }
      var fa = a.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase(), fb = b.normalize("NFD").replace(/[\u0300-\u036f]/g, "").toLowerCase();
      if (fa !== fb) return fa < fb ? -1 : 1;
      // The same letters: unaccented first, then lower case first.
      var la = a.toLowerCase(), lb = b.toLowerCase();
      if (la !== lb) return la < lb ? -1 : 1;
      return a === b ? 0 : a > b ? -1 : 1;
    };
  }
  Collator.prototype.resolvedOptions = function () { return { locale: this._locale, usage: "sort", sensitivity: this._o.sensitivity || "variant", numeric: !!this._o.numeric }; };
  Collator.supportedLocalesOf = supported;

  function ListFormat(locales, options) {
    if (!(this instanceof ListFormat)) throw new TypeError("Constructor Intl.ListFormat requires 'new'");
    this._locale = pick(locales);
    this._o = options || {};
  }
  ListFormat.prototype.format = function (list) {
    var a = Array.from(list, String), es = lang(this._locale) === "es", or = this._o.type === "disjunction";
    var word = es ? (or ? " o " : " y ") : (or ? " or " : " and ");
    if (a.length < 2) return a.join("");
    if (a.length === 2) return a[0] + word + a[1];
    return a.slice(0, -1).join(", ") + (es ? word : "," + word) + a[a.length - 1];
  };
  ListFormat.supportedLocalesOf = supported;

  g.Intl = {
    NumberFormat: NumberFormat, DateTimeFormat: DateTimeFormat, PluralRules: PluralRules, Collator: Collator, ListFormat: ListFormat,
    getCanonicalLocales: function (l) { return supported(l); },
  };
})();` + "`" + `
`}
}
