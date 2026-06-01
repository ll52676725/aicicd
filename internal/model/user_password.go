package model

import (
	"golang.org/x/crypto/bcrypt"
)

// SetPassword 设置用户密码，使用 bcrypt 算法对密码进行哈希处理
// bcrypt 是一种自适应哈希算法，具有抗暴力破解和彩虹表攻击的能力
//
// 参数:
//   - password: 用户输入的明文密码
//
// 返回:
//   - error: 哈希生成失败时返回错误信息
func (u *User) SetPassword(password string) error {
	// 使用 bcrypt 默认成本因子（10）生成哈希
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	// 将哈希值存储到 Password 字段
	u.Password = string(hash)
	return nil
}

// CheckPassword 验证用户输入的密码是否正确
// 将明文密码与存储的 bcrypt 哈希值进行比较
//
// 参数:
//   - password: 用户输入的明文密码
//
// 返回:
//   - bool: 密码正确返回 true，错误返回 false
func (u *User) CheckPassword(password string) bool {
	// bcrypt.CompareHashAndPassword 在密码匹配时返回 nil
	err := bcrypt.CompareHashAndPassword([]byte(u.Password), []byte(password))
	return err == nil
}
