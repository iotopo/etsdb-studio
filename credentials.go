package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/zalando/go-keyring"
)

const credentialService = "com.iotopo.etsdb-studio"

func credentialKey(profile, baseURL, mode, username string) (string, error) {
	if mode != "basic" && mode != "token" {
		return "", fmt.Errorf("请选择密码或 Token 认证")
	}
	baseURL = strings.TrimSuffix(strings.TrimRight(strings.TrimSpace(baseURL), "/"), apiPrefix)
	if mode == "token" {
		username = ""
	}
	data, err := json.Marshal([]string{profile, baseURL, mode, username})
	if err != nil {
		return "", err
	}
	hash := sha256.Sum256(data)
	return hex.EncodeToString(hash[:]), nil
}

func (Service) SavedCredential(profile, baseURL, mode, username string) (string, error) {
	key, err := credentialKey(profile, baseURL, mode, username)
	if err != nil {
		return "", err
	}
	secret, err := keyring.Get(credentialService, key)
	if errors.Is(err, keyring.ErrNotFound) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("读取系统凭据失败：%w", err)
	}
	return secret, nil
}

func (Service) SaveCredential(profile, baseURL, mode, username, secret string) error {
	key, err := credentialKey(profile, baseURL, mode, username)
	if err != nil {
		return err
	}
	if secret == "" {
		return fmt.Errorf("认证信息为空，请重新输入")
	}
	if err := keyring.Set(credentialService, key, secret); err != nil {
		return fmt.Errorf("保存系统凭据失败：%w", err)
	}
	return nil
}

func (Service) DeleteCredential(profile, baseURL, mode, username string) error {
	key, err := credentialKey(profile, baseURL, mode, username)
	if err != nil {
		return err
	}
	if err := keyring.Delete(credentialService, key); err != nil && !errors.Is(err, keyring.ErrNotFound) {
		return fmt.Errorf("清除系统凭据失败：%w", err)
	}
	return nil
}
