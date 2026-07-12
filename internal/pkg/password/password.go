package password

import "golang.org/x/crypto/bcrypt"

func Hash(plain string) (string, error) {
	hashed, err := bcrypt.GenerateFromPassword([]byte(plain), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hashed), nil
}

func Compare(hash string, plain string) bool {
	// hash 来自 users.password_hash，plain 来自登录请求；比较失败统一返回 false。
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(plain)) == nil
}
