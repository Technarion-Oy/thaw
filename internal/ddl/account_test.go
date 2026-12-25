// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"thaw/internal/externalvolume"
	"thaw/internal/failovergroup"
	"thaw/internal/nativeapp"
	"thaw/internal/networkpolicy"
	"thaw/internal/postgresinstance"
	"thaw/internal/provisionedthroughput"
	"thaw/internal/replicationgroup"
	"thaw/internal/resourcemonitor"
	"thaw/internal/sfconnection"
	"thaw/internal/sqlgrammar"
)

func assertValidAccountSQL(t *testing.T, sql string) {
	t.Helper()
	for _, stmt := range strings.Split(sql, ";") {
		trimmed := strings.TrimSpace(stmt)
		if trimmed == "" {
			continue
		}
		v := sqlgrammar.New(trimmed)
		if !v.ParseTopLevel() {
			t.Fatalf("reconstructed SQL failed sqlgrammar validation:\n%s", trimmed)
		}
	}
}

func TestAccountObjectReconstructionDDL(t *testing.T) {
	t.Run("resource monitor", func(t *testing.T) {
		sql, err := ReconstructResourceMonitorDDL(resourcemonitor.ResourceMonitorRow{
			Name:        "RM_PROD",
			CreditQuota: "500",
			Frequency:   "MONTHLY",
			StartTime:   "2026-01-01 00:00:00",
			NotifyUsers: "ADMIN1, ADMIN2",
			Triggers:    []resourcemonitor.Trigger{{Threshold: 80, Action: "NOTIFY"}, {Threshold: 100, Action: "SUSPEND"}},
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("network policy", func(t *testing.T) {
		sql, err := ReconstructNetworkPolicyDDL(
			networkpolicy.NetworkPolicyRow{Name: "CORP_NP", Comment: "corp"},
			networkpolicy.DescribeResult{
				AllowedNetworkRuleList: []string{"GOV.SEC.ALLOW_OFFICE"},
				BlockedIPList:          []string{"192.0.2.1"},
			},
		)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("external volume", func(t *testing.T) {
		sql, err := ReconstructExternalVolumeDDL(
			externalvolume.ExternalVolumeRow{Name: "EV_ICEBERG", AllowWrites: true, Comment: "iceberg"},
			externalvolume.DescribeResult{
				AllowWrites: "true",
				Locations: []externalvolume.StorageLocationDetail{
					{
						Name:              "loc_s3",
						StorageProvider:   "S3",
						StorageBaseURL:    "s3://my-bucket/iceberg/",
						StorageAwsRoleArn: "arn:aws:iam::123456789012:role/sf",
						EncryptionType:    "AWS_SSE_S3",
					},
				},
			},
		)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("failover group primary and replica", func(t *testing.T) {
		pri, err := ReconstructFailoverGroupDDL(
			failovergroup.FailoverGroupRow{
				Name:            "DR_FG",
				IsPrimary:       true,
				ObjectTypes:     []string{"DATABASES", "ROLES"},
				AllowedAccounts: []string{"ORG.DR"},
			},
			failovergroup.ObjectsResult{Databases: []string{"PROD_DB"}},
		)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, pri)

		sec, err := ReconstructFailoverGroupDDL(
			failovergroup.FailoverGroupRow{
				Name:      "DR_FG",
				IsPrimary: false,
				Primary:   "ORG.PROD.DR_FG",
			},
			failovergroup.ObjectsResult{},
		)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sec)
	})

	t.Run("replication group", func(t *testing.T) {
		sql, err := ReconstructReplicationGroupDDL(
			replicationgroup.ReplicationGroupRow{
				Name:            "REP_GRP",
				IsPrimary:       true,
				ObjectTypes:     []string{"ROLES"},
				AllowedAccounts: []string{"ORG.DR"},
			},
			replicationgroup.ObjectsResult{},
		)
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("connection with failover targets", func(t *testing.T) {
		sql, err := ReconstructConnectionDDL(sfconnection.ConnectionRow{
			Name:                      "APP_CONN",
			IsPrimary:                 true,
			FailoverAllowedToAccounts: []string{"ORG.DR"},
			Comment:                   "redirect",
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("application package", func(t *testing.T) {
		sql, err := ReconstructApplicationPackageDDL(nativeapp.ApplicationPackageRow{
			Name:          "MY_PKG",
			Distribution:  "EXTERNAL",
			RetentionTime: "7",
			Comment:       "pkg",
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("postgres instance", func(t *testing.T) {
		sql, err := ReconstructPostgresInstanceDDL(postgresinstance.PostgresInstanceRow{
			Name:             "PG_PROD",
			ComputeFamily:    "STANDARD_M",
			StorageSizeGB:    "100",
			PostgresVersion:  "17",
			HighAvailability: true,
			Comment:          "pg",
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})

	t.Run("provisioned throughput", func(t *testing.T) {
		sql, err := ReconstructProvisionedThroughputDDL(provisionedthroughput.ProvisionedThroughputRow{
			Name:          "PTU_1",
			CloudProvider: "aws",
			Model:         "llama3.1-70b",
			PTUs:          "10",
			TermStart:     "2026-06-01",
			TermEnd:       "2026-07-01",
		})
		if err != nil {
			t.Fatalf("err: %v", err)
		}
		assertValidAccountSQL(t, sql)
	})
}

func TestWriteAccountSQL(t *testing.T) {
	dir := t.TempDir()
	if err := writeAccountSQL(dir, "resource_monitors", "RM_1", "CREATE RESOURCE MONITOR RM_1"); err != nil {
		t.Fatalf("write err: %v", err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "_account", "resource_monitors", "RM_1.sql"))
	if err != nil {
		t.Fatalf("read err: %v", err)
	}
	if string(b) != "CREATE RESOURCE MONITOR RM_1;\n" {
		t.Fatalf("unexpected file content: %q", string(b))
	}
}
