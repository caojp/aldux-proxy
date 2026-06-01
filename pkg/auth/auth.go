package auth

import (
	"crypto/subtle"
	"encoding/binary"
	"fmt"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

type User struct {
	Username     string
	PasswordHash []byte
}

type Authenticator struct {
	users map[string]*User
	mu    sync.RWMutex
}

func NewAuthenticator() *Authenticator {
	return &Authenticator{
		users: make(map[string]*User),
	}
}

func (a *Authenticator) AddUser(username, password string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("密码哈希失败: %w", err)
	}

	a.mu.Lock()
	a.users[username] = &User{
		Username:     username,
		PasswordHash: hash,
	}
	a.mu.Unlock()
	return nil
}

func (a *Authenticator) ValidateUser(username, password string) bool {
	a.mu.RLock()
	user, exists := a.users[username]
	if !exists {
		a.mu.RUnlock()
		return false
	}
	hash := user.PasswordHash
	a.mu.RUnlock()

	err := bcrypt.CompareHashAndPassword(hash, []byte(password))
	return err == nil
}

func (a *Authenticator) RemoveUser(username string) {
	a.mu.Lock()
	delete(a.users, username)
	a.mu.Unlock()
}

func (a *Authenticator) HasUser(username string) bool {
	a.mu.RLock()
	_, exists := a.users[username]
	a.mu.RUnlock()
	return exists
}

type AuthFrame struct {
	Type      byte
	Username  string
	Password  string
	Timestamp uint64
}

const (
	AuthTypeLogin    = 1
	AuthTypeResponse = 2
	AuthTypeLogout   = 3
)

const (
	AuthSuccess         = 0
	AuthFailure         = 1
	AuthInvalidUsername = 2
	AuthInvalidPassword = 3
	AuthUserDisabled    = 4
	AuthTimeout         = 5
)

func EncodeAuthFrame(frame *AuthFrame) []byte {
	usernameLen := len(frame.Username)
	passwordLen := len(frame.Password)

	totalLen := 1 + 2 + usernameLen + 2 + passwordLen + 8
	result := make([]byte, totalLen)

	offset := 0
	result[offset] = frame.Type
	offset++

	binary.BigEndian.PutUint16(result[offset:offset+2], uint16(usernameLen))
	offset += 2
	copy(result[offset:offset+usernameLen], frame.Username)
	offset += usernameLen

	binary.BigEndian.PutUint16(result[offset:offset+2], uint16(passwordLen))
	offset += 2
	copy(result[offset:offset+passwordLen], frame.Password)
	offset += passwordLen

	binary.BigEndian.PutUint64(result[offset:offset+8], frame.Timestamp)

	return result
}

func DecodeAuthFrame(data []byte) (*AuthFrame, error) {
	if len(data) < 13 {
		return nil, fmt.Errorf("认证帧数据太短")
	}

	offset := 0
	frame := &AuthFrame{}

	frame.Type = data[offset]
	offset++

	usernameLen := int(binary.BigEndian.Uint16(data[offset : offset+2]))
	offset += 2

	if usernameLen > 1024 {
		return nil, fmt.Errorf("用户名长度超过限制")
	}

	if len(data) < offset+usernameLen+2+8 {
		return nil, fmt.Errorf("认证帧数据不完整")
	}

	frame.Username = string(data[offset : offset+usernameLen])
	offset += usernameLen

	passwordLen := int(binary.BigEndian.Uint16(data[offset : offset+2]))
	offset += 2

	if passwordLen > 1024 {
		return nil, fmt.Errorf("密码长度超过限制")
	}

	if len(data) < offset+passwordLen+8 {
		return nil, fmt.Errorf("认证帧数据不完整")
	}

	frame.Password = string(data[offset : offset+passwordLen])
	offset += passwordLen

	frame.Timestamp = binary.BigEndian.Uint64(data[offset : offset+8])

	return frame, nil
}

func EncodeAuthResponse(success bool, code byte) []byte {
	result := make([]byte, 2)
	result[0] = AuthTypeResponse
	if success {
		result[1] = AuthSuccess
	} else {
		result[1] = code
	}
	return result
}

func DecodeAuthResponse(data []byte) (bool, byte) {
	if len(data) < 2 || data[0] != AuthTypeResponse {
		return false, AuthFailure
	}
	return data[1] == AuthSuccess, data[1]
}

func SecureCompare(a, b []byte) bool {
	return subtle.ConstantTimeCompare(a, b) == 1
}

func HashPassword(password string) ([]byte, error) {
	return bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
}

func CheckPassword(hash, password []byte) bool {
	err := bcrypt.CompareHashAndPassword(hash, []byte(password))
	return err == nil
}
