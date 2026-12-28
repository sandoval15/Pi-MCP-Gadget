package panel

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"net/http"
	"os"
	"sync"
	"time"
)

const (
	cookieName  = "pi_panel"
	iterations  = 50_000 // cerca de un segundo en la Zero W
	minPassword = 8
)

// auth guarda la contraseña derivada. La sesión sale de ella, así que
// sobrevive a los reinicios y cambia al borrar el fichero.
type auth struct {
	path   string
	mu     sync.Mutex
	stored *credential
}

type credential struct {
	Salt []byte `json:"salt"`
	Hash []byte `json:"hash"`
}

func loadAuth(path string) (*auth, error) {
	a := &auth{path: path}
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return a, nil
	}
	if err != nil {
		return nil, err
	}
	a.stored = new(credential)
	if err := json.Unmarshal(data, a.stored); err != nil || len(a.stored.Hash) != 32 {
		return nil, errors.New("el fichero de la contraseña está dañado: bórralo para crear otra")
	}
	return a, nil
}

func (a *auth) configured() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stored != nil
}

// login crea la contraseña la primera vez y después la comprueba. El cerrojo
// deja un solo intento a la vez, y cada fallo cuesta un segundo más.
func (a *auth) login(password string) (string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.stored == nil {
		if len(password) < minPassword {
			return "", userError("La contraseña debe tener al menos 8 caracteres.")
		}
		c := credential{Salt: make([]byte, 16)}
		rand.Read(c.Salt)
		var err error
		if c.Hash, err = derive(password, c.Salt); err != nil {
			return "", err
		}
		data, err := json.Marshal(c)
		if err != nil {
			return "", err
		}
		if err := os.WriteFile(a.path+".tmp", data, 0o600); err != nil {
			return "", err
		}
		if err := os.Rename(a.path+".tmp", a.path); err != nil {
			return "", err
		}
		a.stored = &c
		return a.session(), nil
	}
	hash, err := derive(password, a.stored.Salt)
	if err != nil {
		return "", err
	}
	if !hmac.Equal(hash, a.stored.Hash) {
		time.Sleep(time.Second)
		return "", userError("La contraseña no es correcta.")
	}
	return a.session(), nil
}

func derive(password string, salt []byte) ([]byte, error) {
	return pbkdf2.Key(sha256.New, password, salt, iterations, 32)
}

func (a *auth) session() string {
	mac := hmac.New(sha256.New, a.stored.Hash)
	mac.Write([]byte("sesion"))
	return hex.EncodeToString(mac.Sum(nil))
}

func (a *auth) valid(r *http.Request) bool {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.stored != nil && hmac.Equal([]byte(cookie.Value), []byte(a.session()))
}
