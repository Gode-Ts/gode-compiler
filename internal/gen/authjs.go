package gen

// The runtime of gode's next-auth: Auth.js's session tokens, JWE of
// "dir" and A256CBC-HS512 with a key HKDF derives from the secret and
// the cookie's name, as @auth/core's jwt encode and decode write and
// read them, and the hashes and random strings of its CSRF tokens.

func init() {
	helperDefs["godeAuthJS"] = helperDef{imports: []string{"crypto/aes", "crypto/cipher", "crypto/hkdf", "crypto/hmac", "crypto/rand", "crypto/sha256", "crypto/sha512", "crypto/subtle", "encoding/base64", "encoding/binary", "encoding/hex", "encoding/json", "fmt", "strings", "time"}, code: `
// godeAuthKey is the key Auth.js derives for enc from the secret and
// the salt, the session cookie's name, and its JWK thumbprint, its kid.
func godeAuthKey(enc, secret, salt string) ([]byte, string, bool) {
	n := 0
	switch enc {
	case "A256CBC-HS512":
		n = 64
	case "A256GCM":
		n = 32
	default:
		return nil, "", false
	}
	key, err := hkdf.Key(sha256.New, []byte(secret), []byte(salt), "Auth.js Generated Encryption Key ("+salt+")", n)
	if err != nil {
		return nil, "", false
	}
	jwk := ` + "`" + `{"k":"` + "`" + ` + base64.RawURLEncoding.EncodeToString(key) + ` + "`" + `","kty":"oct"}` + "`" + `
	var sum []byte
	if n == 64 {
		s := sha512.Sum512([]byte(jwk))
		sum = s[:]
	} else {
		s := sha256.Sum256([]byte(jwk))
		sum = s[:]
	}
	return key, base64.RawURLEncoding.EncodeToString(sum), true
}

// godeAuthTag is A256CBC-HS512's authentication tag of aad, iv and the
// ciphertext under the key's first half.
func godeAuthTag(macKey []byte, aad, iv, ct []byte) []byte {
	m := hmac.New(sha512.New, macKey)
	m.Write(aad)
	m.Write(iv)
	m.Write(ct)
	var al [8]byte
	binary.BigEndian.PutUint64(al[:], uint64(len(aad))*8)
	m.Write(al[:])
	return m.Sum(nil)[:32]
}

// godeAuthEncode writes the token, a JSON object, as Auth.js's session
// token: issued now, expiring after maxAge seconds, with a new jti.
func godeAuthEncode(payload, secret, salt string, maxAge float64) string {
	claims := map[string]json.RawMessage{}
	if err := json.Unmarshal([]byte(payload), &claims); err != nil {
		panic(fmt.Sprintf("next-auth: the token is not a JSON object: %v", err))
	}
	now := time.Now().Unix()
	claims["iat"] = json.RawMessage(fmt.Sprint(now))
	claims["exp"] = json.RawMessage(fmt.Sprint(now + int64(maxAge)))
	var id [16]byte
	rand.Read(id[:])
	id[6] = id[6]&0x0f | 0x40
	id[8] = id[8]&0x3f | 0x80
	jti, _ := json.Marshal(fmt.Sprintf("%x-%x-%x-%x-%x", id[0:4], id[4:6], id[6:8], id[8:10], id[10:]))
	claims["jti"] = jti
	plain, _ := json.Marshal(claims)
	key, kid, _ := godeAuthKey("A256CBC-HS512", secret, salt)
	header := base64.RawURLEncoding.EncodeToString([]byte(` + "`" + `{"alg":"dir","enc":"A256CBC-HS512","kid":"` + "`" + ` + kid + ` + "`" + `"}` + "`" + `))
	iv := make([]byte, 16)
	rand.Read(iv)
	pad := 16 - len(plain)%16
	padded := append(plain, make([]byte, pad)...)
	for i := len(plain); i < len(padded); i++ {
		padded[i] = byte(pad)
	}
	block, _ := aes.NewCipher(key[32:])
	ct := make([]byte, len(padded))
	cipher.NewCBCEncrypter(block, iv).CryptBlocks(ct, padded)
	tag := godeAuthTag(key[:32], []byte(header), iv, ct)
	enc := base64.RawURLEncoding.EncodeToString
	return header + ".." + enc(iv) + "." + enc(ct) + "." + enc(tag)
}

// godeAuthDecode reads a session token Auth.js (or godeAuthEncode)
// wrote: its claims as JSON, or nil when it is not one of this secret
// and salt, or has expired (15 seconds of tolerance, as Auth.js's).
func godeAuthDecode(token, secret, salt string) *string {
	parts := strings.Split(token, ".")
	if len(parts) != 5 || parts[1] != "" {
		return nil
	}
	dec := base64.RawURLEncoding.DecodeString
	rawHeader, err := dec(parts[0])
	if err != nil {
		return nil
	}
	var header struct {
		Alg string ` + "`json:\"alg\"`" + `
		Enc string ` + "`json:\"enc\"`" + `
		Kid *string ` + "`json:\"kid\"`" + `
	}
	if json.Unmarshal(rawHeader, &header) != nil || header.Alg != "dir" {
		return nil
	}
	key, kid, ok := godeAuthKey(header.Enc, secret, salt)
	if !ok || header.Kid != nil && *header.Kid != kid {
		return nil
	}
	iv, err1 := dec(parts[2])
	ct, err2 := dec(parts[3])
	tag, err3 := dec(parts[4])
	if err1 != nil || err2 != nil || err3 != nil {
		return nil
	}
	aad := []byte(parts[0])
	var plain []byte
	if header.Enc == "A256GCM" {
		block, _ := aes.NewCipher(key)
		gcm, err := cipher.NewGCM(block)
		if err != nil || len(iv) != gcm.NonceSize() {
			return nil
		}
		if plain, err = gcm.Open(nil, iv, append(ct, tag...), aad); err != nil {
			return nil
		}
	} else {
		if len(iv) != 16 || len(ct) == 0 || len(ct)%16 != 0 || subtle.ConstantTimeCompare(tag, godeAuthTag(key[:32], aad, iv, ct)) != 1 {
			return nil
		}
		block, _ := aes.NewCipher(key[32:])
		plain = make([]byte, len(ct))
		cipher.NewCBCDecrypter(block, iv).CryptBlocks(plain, ct)
		pad := int(plain[len(plain)-1])
		if pad == 0 || pad > 16 {
			return nil
		}
		plain = plain[:len(plain)-pad]
	}
	var claims struct {
		Exp *float64 ` + "`json:\"exp\"`" + `
		Nbf *float64 ` + "`json:\"nbf\"`" + `
	}
	if json.Unmarshal(plain, &claims) != nil {
		return nil
	}
	now := float64(time.Now().Unix())
	if claims.Exp != nil && now > *claims.Exp+15 || claims.Nbf != nil && now < *claims.Nbf-15 {
		return nil
	}
	s := string(plain)
	return &s
}

// godeAuthSha256 is the hex SHA-256 of s, as Auth.js hashes CSRF tokens.
func godeAuthSha256(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// godeAuthRandom is 32 random bytes in hex, as Auth.js's randomString(32).
func godeAuthRandom() string {
	b := make([]byte, 32)
	rand.Read(b)
	return hex.EncodeToString(b)
}
`}
}
