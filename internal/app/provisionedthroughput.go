// SPDX-License-Identifier: GPL-3.0-or-later

package app

import (
	"thaw/internal/apperrors"
	"thaw/internal/provisionedthroughput"
	"thaw/internal/snowflake"
)

// ListProvisionedThroughput returns rows from SHOW PROVISIONED THROUGHPUT.
func (s *AccountService) ListProvisionedThroughput() ([]provisionedthroughput.ProvisionedThroughputRow, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return provisionedthroughput.List(s.app.fctx(FeatureAccountAdmin), client)
}

// DescribeProvisionedThroughput returns property/value rows from DESCRIBE PROVISIONED THROUGHPUT.
func (s *AccountService) DescribeProvisionedThroughput(name string) ([]snowflake.PropertyPair, error) {
	client := s.app.currentClient()
	if client == nil {
		return nil, apperrors.ErrNotConnected
	}
	return provisionedthroughput.Describe(s.app.fctx(FeatureAccountAdmin), client, name)
}

// BuildCreateProvisionedThroughputSQL returns CREATE PROVISIONED THROUGHPUT DDL for live preview.
func (s *AccountService) BuildCreateProvisionedThroughputSQL(params provisionedthroughput.CreateParams) (string, error) {
	return provisionedthroughput.BuildCreateSQL(params)
}

// CreateProvisionedThroughput builds and executes CREATE [OR REPLACE] PROVISIONED THROUGHPUT.
func (s *AccountService) CreateProvisionedThroughput(params provisionedthroughput.CreateParams) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return provisionedthroughput.Create(s.app.fctx(FeatureAccountAdmin), client, params)
}

// DropProvisionedThroughput drops the named provisioned throughput resource.
func (s *AccountService) DropProvisionedThroughput(name string) error {
	client := s.app.currentClient()
	if client == nil {
		return apperrors.ErrNotConnected
	}
	return provisionedthroughput.Drop(s.app.fctx(FeatureAccountAdmin), client, name)
}
