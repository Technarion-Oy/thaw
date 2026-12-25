// SPDX-License-Identifier: GPL-3.0-or-later

package externalvolume

import (
	"strings"
	"testing"

	"thaw/internal/snowflake"
	"thaw/internal/sqlgrammar"
)

func assertValidSQL(t *testing.T, sql string) {
	t.Helper()
	v := sqlgrammar.New(sql)
	if !v.ParseTopLevel() {
		t.Fatalf("generated SQL failed sqlgrammar validation:\n%s", sql)
	}
}

func TestBuildCreateSQLProviders(t *testing.T) {
	tests := []struct {
		name    string
		params  CreateParams
		wants   []string
		wantErr bool
	}{
		{
			name: "S3 with KMS encryption and privatelink",
			params: CreateParams{
				Name:        "my_vol",
				OrReplace:   true,
				AllowWrites: true,
				Comment:     "iceberg volume",
				StorageLocations: []StorageLocation{{
					Name:                     "s3-us-east-1",
					StorageProvider:          "S3",
					StorageBaseURL:           "s3://my-bucket/iceberg/",
					StorageAwsRoleArn:        "arn:aws:iam::123456789012:role/sf-role",
					StorageAwsAccessPointArn: "arn:aws:s3:us-east-1:123456789012:accesspoint/ap",
					StorageAwsExternalId:     "ext-123",
					EncryptionType:           "AWS_SSE_KMS",
					KmsKeyId:                 "arn:aws:kms:us-east-1:123456789012:key/abc",
					UsePrivatelinkEndpoint:   true,
				}},
			},
			wants: []string{
				"CREATE OR REPLACE EXTERNAL VOLUME my_vol",
				"STORAGE_PROVIDER = 'S3'",
				"STORAGE_AWS_ROLE_ARN = 'arn:aws:iam::123456789012:role/sf-role'",
				"STORAGE_AWS_ACCESS_POINT_ARN = 'arn:aws:s3:us-east-1:123456789012:accesspoint/ap'",
				"STORAGE_AWS_EXTERNAL_ID = 'ext-123'",
				"ENCRYPTION = (TYPE = 'AWS_SSE_KMS' KMS_KEY_ID = 'arn:aws:kms:us-east-1:123456789012:key/abc')",
				"USE_PRIVATELINK_ENDPOINT = TRUE",
				"ALLOW_WRITES = TRUE",
				"COMMENT = 'iceberg volume'",
			},
		},
		{
			name: "S3GOV and S3CHINA",
			params: CreateParams{
				Name:        "gov_vol",
				IfNotExists: true,
				AllowWrites: false,
				StorageLocations: []StorageLocation{
					{
						Name:              "gov-loc",
						StorageProvider:   "S3GOV",
						StorageBaseURL:    "s3gov://bucket/path/",
						StorageAwsRoleArn: "arn:aws-us-gov:iam::123:role/r",
						EncryptionType:    "AWS_SSE_S3",
					},
					{
						Name:              "cn-loc",
						StorageProvider:   "S3CHINA",
						StorageBaseURL:    "s3china://bucket/path/",
						StorageAwsRoleArn: "arn:aws-cn:iam::123:role/r",
						EncryptionType:    "NONE",
					},
				},
			},
			wants: []string{
				"CREATE EXTERNAL VOLUME IF NOT EXISTS gov_vol",
				"STORAGE_PROVIDER = 'S3GOV'",
				"STORAGE_PROVIDER = 'S3CHINA'",
				"ALLOW_WRITES = FALSE",
			},
		},
		{
			name: "S3COMPAT with endpoint and credentials",
			params: CreateParams{
				Name:          "CompatVol",
				CaseSensitive: true,
				AllowWrites:   true,
				StorageLocations: []StorageLocation{{
					Name:            "minio",
					StorageProvider: "S3COMPAT",
					StorageBaseURL:  "s3compat://bucket/prefix/",
					StorageEndpoint: "s3.example.com",
					AwsKeyId:        "AKIA_TEST",
					AwsSecretKey:    "sec'ret\\val",
				}},
			},
			wants: []string{
				`CREATE EXTERNAL VOLUME "CompatVol"`,
				"STORAGE_PROVIDER = 'S3COMPAT'",
				"STORAGE_ENDPOINT = 's3.example.com'",
				`CREDENTIALS = (AWS_KEY_ID = 'AKIA_TEST' AWS_SECRET_KEY = 'sec''ret\\val')`,
			},
		},
		{
			name: "GCS with KMS",
			params: CreateParams{
				Name:        "gcs_vol",
				AllowWrites: true,
				StorageLocations: []StorageLocation{{
					Name:            "gcs-1",
					StorageProvider: "GCS",
					StorageBaseURL:  "gcs://my-gcs-bucket/data/",
					EncryptionType:  "GCS_SSE_KMS",
					KmsKeyId:        "projects/p/locations/l/keyRings/r/cryptoKeys/k",
				}},
			},
			wants: []string{
				"STORAGE_PROVIDER = 'GCS'",
				"ENCRYPTION = (TYPE = 'GCS_SSE_KMS' KMS_KEY_ID = 'projects/p/locations/l/keyRings/r/cryptoKeys/k')",
			},
		},
		{
			name: "AZURE with tenant id",
			params: CreateParams{
				Name:        "az_vol",
				AllowWrites: true,
				StorageLocations: []StorageLocation{{
					Name:                   "az-1",
					StorageProvider:        "AZURE",
					StorageBaseURL:         "azure://acct.blob.core.windows.net/container/",
					AzureTenantId:          "tenant-uuid",
					UsePrivatelinkEndpoint: true,
				}},
			},
			wants: []string{
				"STORAGE_PROVIDER = 'AZURE'",
				"AZURE_TENANT_ID = 'tenant-uuid'",
				"USE_PRIVATELINK_ENDPOINT = TRUE",
			},
		},
		{
			name:    "missing name",
			params:  CreateParams{StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "GCS", StorageBaseURL: "gcs://b/"}}},
			wantErr: true,
		},
		{
			name:    "mutually exclusive replace and if not exists",
			params:  CreateParams{Name: "v", OrReplace: true, IfNotExists: true, StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "GCS", StorageBaseURL: "gcs://b/"}}},
			wantErr: true,
		},
		{
			name:    "no locations",
			params:  CreateParams{Name: "v"},
			wantErr: true,
		},
		{
			name:    "S3 missing role arn",
			params:  CreateParams{Name: "v", StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "S3", StorageBaseURL: "s3://b/"}}},
			wantErr: true,
		},
		{
			name:    "S3COMPAT missing credentials",
			params:  CreateParams{Name: "v", StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "S3COMPAT", StorageBaseURL: "s3compat://b/", StorageEndpoint: "e"}}},
			wantErr: true,
		},
		{
			name:    "AZURE missing tenant",
			params:  CreateParams{Name: "v", StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "AZURE", StorageBaseURL: "azure://b/"}}},
			wantErr: true,
		},
		{
			name:    "invalid provider",
			params:  CreateParams{Name: "v", StorageLocations: []StorageLocation{{Name: "a", StorageProvider: "DROPBOX", StorageBaseURL: "x://b/"}}},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := BuildCreateSQL(tt.params)
			if tt.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %q", got)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			for _, w := range tt.wants {
				if !strings.Contains(got, w) {
					t.Errorf("expected %q in SQL:\n%s", w, got)
				}
			}
			assertValidSQL(t, got)
		})
	}
}

func TestAlterDropUndropVerifySQL(t *testing.T) {
	sql, err := BuildAlterPropertySQL("MY_VOL", "allowWrites", "false")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sql != `ALTER EXTERNAL VOLUME "MY_VOL" SET ALLOW_WRITES = FALSE` {
		t.Errorf("got %q", sql)
	}
	assertValidSQL(t, sql)

	sql, err = BuildAlterPropertySQL("MY_VOL", "comment", "a'b\\")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sql != `ALTER EXTERNAL VOLUME "MY_VOL" SET COMMENT = 'a''b\\'` {
		t.Errorf("got %q", sql)
	}
	assertValidSQL(t, sql)

	if _, err := BuildAlterPropertySQL("MY_VOL", "bogus", "x"); err == nil {
		t.Error("expected error for unknown property")
	}

	addSQL, err := BuildAddStorageLocationSQL("MY_VOL", StorageLocation{
		Name:            "gcs-2",
		StorageProvider: "GCS",
		StorageBaseURL:  "gcs://b2/",
	})
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	assertValidSQL(t, addSQL)

	remSQL, err := BuildRemoveStorageLocationSQL("MY_VOL", "gcs-2")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if remSQL != `ALTER EXTERNAL VOLUME "MY_VOL" REMOVE STORAGE_LOCATION 'gcs-2'` {
		t.Errorf("got %q", remSQL)
	}
	assertValidSQL(t, remSQL)

	dropSQL, err := BuildDropSQL("MY_VOL")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if dropSQL != `DROP EXTERNAL VOLUME "MY_VOL"` {
		t.Errorf("got %q", dropSQL)
	}
	assertValidSQL(t, dropSQL)

	undropSQL, err := BuildUndropSQL("my_vol", false)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if undropSQL != `UNDROP EXTERNAL VOLUME my_vol` {
		t.Errorf("got %q", undropSQL)
	}
	assertValidSQL(t, undropSQL)

	verifySQL, err := BuildVerifySQL("MY_VOL")
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if verifySQL != `SELECT SYSTEM$VERIFY_EXTERNAL_VOLUME('"MY_VOL"')` {
		t.Errorf("got %q", verifySQL)
	}
}

func TestParseShowDescribeVerify(t *testing.T) {
	if rows := ParseShowResult(nil); len(rows) != 0 || rows == nil {
		t.Fatalf("expected non-nil empty slice, got %#v", rows)
	}
	showRes := &snowflake.QueryResult{
		Columns: []string{"name", "allow_writes", "comment"},
		Rows: [][]any{
			{"VOL1", "true", "prod"},
			{"VOL2", "false", ""},
		},
	}
	rows := ParseShowResult(showRes)
	if len(rows) != 2 || !rows[0].AllowWrites || rows[1].AllowWrites || rows[0].Comment != "prod" {
		t.Fatalf("unexpected show rows: %+v", rows)
	}

	descRes := &snowflake.QueryResult{
		Columns: []string{"parent_property", "property", "property_type", "property_value", "property_default"},
		Rows: [][]any{
			{"", "ALLOW_WRITES", "Boolean", "true", "true"},
			{"", "COMMENT", "String", "my vol", ""},
			{"STORAGE_LOCATIONS", "ACTIVE", "String", "loc1", ""},
			{"STORAGE_LOCATIONS", "STORAGE_LOCATION_1", "String", `{"NAME":"loc1","STORAGE_PROVIDER":"S3","STORAGE_BASE_URL":"s3://b/","STORAGE_AWS_IAM_USER_ARN":"arn:aws:iam::999:user/u","STORAGE_AWS_EXTERNAL_ID":"ext1","ENCRYPTION_TYPE":"AWS_SSE_S3"}`, ""},
		},
	}
	desc := ParseDescribeResult(descRes)
	if desc.AllowWrites != "true" || desc.Comment != "my vol" || desc.Active != "loc1" {
		t.Fatalf("unexpected describe scalars: %+v", desc)
	}
	if len(desc.Locations) != 1 || desc.Locations[0].StorageAwsIamUserArn != "arn:aws:iam::999:user/u" || desc.Locations[0].StorageAwsExternalId != "ext1" {
		t.Fatalf("unexpected describe locations: %+v", desc.Locations)
	}

	vOK := ParseVerifyResult(&snowflake.QueryResult{
		Columns: []string{"SYSTEM$VERIFY_EXTERNAL_VOLUME"},
		Rows:    [][]any{{`{"success":true,"storageLocation":"s3://b/"}`}},
	})
	if !vOK.Success || vOK.StorageLocation != "s3://b/" {
		t.Fatalf("unexpected verify ok: %+v", vOK)
	}

	vFail := ParseVerifyResult(&snowflake.QueryResult{
		Columns: []string{"SYSTEM$VERIFY_EXTERNAL_VOLUME"},
		Rows:    [][]any{{`{"success":false,"errorCode":"391401","message":"Access Denied"}`}},
	})
	if vFail.Success || vFail.ErrorCode != "391401" || vFail.Message != "Access Denied" {
		t.Fatalf("unexpected verify fail: %+v", vFail)
	}
}
