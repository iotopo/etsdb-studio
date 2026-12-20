package main

import (
	"context"
	"fmt"

	etsdb "github.com/iotopo/etsdb-clients/go"
)

func (Service) Permissions(baseURL, username, password, token, database, table string) ([]string, error) {
	return callClient(baseURL, username, password, token, func(c *etsdb.Client) ([]string, error) {
		return c.GetPermissions(context.Background(), etsdb.PermissionOptions{Database: database, Table: table})
	})
}

func (Service) SetRetention(baseURL, username, password, token, database, retention string) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		return true, c.SetDatabaseRetention(context.Background(), database, retention)
	})
	return err
}

func (Service) DropDatabase(baseURL, username, password, token, database string) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		if database == "_internal" {
			return false, fmt.Errorf("系统数据库不支持删除")
		}
		return true, c.DropDatabase(context.Background(), database)
	})
	return err
}

func (Service) DropTable(baseURL, username, password, token, database, table string) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		if database == "_internal" {
			return false, fmt.Errorf("系统数据库不支持删除数据表")
		}
		return true, c.DropTable(context.Background(), database, table)
	})
	return err
}

func (Service) SetMonitoring(baseURL, username, password, token string, config MonitoringConfig) error {
	_, err := callClient(baseURL, username, password, token, func(c *etsdb.Client) (bool, error) {
		return true, c.SetMonitoringConfig(context.Background(), etsdb.MonitoringConfig{
			Enabled: config.Enabled, Interval: config.Interval, Retention: config.Retention,
		})
	})
	return err
}
