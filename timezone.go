package main

import (
	"fmt"
	"time"
	_ "time/tzdata" // Make IANA timezone validation available in packaged Windows builds.
)

func (Service) ValidateTimezone(name string) error {
	if name == "" {
		return fmt.Errorf("请选择或输入 IANA 时区名称")
	}
	if _, err := time.LoadLocation(name); err != nil {
		return fmt.Errorf("无效时区，请使用 IANA 名称，例如 Asia/Shanghai")
	}
	return nil
}
