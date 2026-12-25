// SPDX-License-Identifier: GPL-3.0-or-later

package ddl

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	"thaw/internal/externalvolume"
	"thaw/internal/failovergroup"
	"thaw/internal/filesystem"
	"thaw/internal/nativeapp"
	"thaw/internal/networkpolicy"
	"thaw/internal/postgresinstance"
	"thaw/internal/provisionedthroughput"
	"thaw/internal/replicationgroup"
	"thaw/internal/resourcemonitor"
	"thaw/internal/sfconnection"
	"thaw/internal/snowflake"
)

// AccountExportResult reports the outcome of exporting account-level objects.
type AccountExportResult struct {
	Roles                 int      `json:"roles"`
	Warehouses            int      `json:"warehouses"`
	Users                 int      `json:"users"`
	ResourceMonitors      int      `json:"resourceMonitors"`
	NetworkPolicies       int      `json:"networkPolicies"`
	ExternalVolumes       int      `json:"externalVolumes"`
	Integrations          int      `json:"integrations"`
	FailoverGroups        int      `json:"failoverGroups"`
	ReplicationGroups     int      `json:"replicationGroups"`
	Connections           int      `json:"connections"`
	ApplicationPackages   int      `json:"applicationPackages"`
	PostgresInstances     int      `json:"postgresInstances"`
	ProvisionedThroughput int      `json:"provisionedThroughput"`
	Errors                []string `json:"errors,omitempty"`
}

func writeAccountSQL(outputDir, subdir, name, src string) error {
	path := filepath.Join(outputDir, "_account", subdir, filesystem.SanitizeFilename(name)+".sql")
	trimmed := strings.TrimRight(src, " \t\r\n")
	if trimmed != "" && !strings.HasSuffix(trimmed, ";") {
		trimmed += ";"
	}
	return filesystem.WriteFile(path, trimmed+"\n")
}

// ReconstructResourceMonitorDDL builds a CREATE RESOURCE MONITOR statement from
// a SHOW RESOURCE MONITORS row.
func ReconstructResourceMonitorDDL(r resourcemonitor.ResourceMonitorRow) (string, error) {
	var notifyUsers []string
	for _, u := range strings.Split(r.NotifyUsers, ",") {
		if trimmed := strings.TrimSpace(u); trimmed != "" {
			notifyUsers = append(notifyUsers, trimmed)
		}
	}
	return resourcemonitor.BuildCreateSQL(resourcemonitor.CreateParams{
		Name:           r.Name,
		IfNotExists:    true,
		CaseSensitive:  snowflake.NeedsQuoting(r.Name),
		CreditQuota:    r.CreditQuota,
		Frequency:      r.Frequency,
		StartTimestamp: r.StartTime,
		EndTimestamp:   r.EndTime,
		NotifyUsers:    notifyUsers,
		Triggers:       r.Triggers,
	})
}

// ReconstructNetworkPolicyDDL builds a CREATE NETWORK POLICY statement from
// SHOW NETWORK POLICIES + DESCRIBE NETWORK POLICY metadata.
func ReconstructNetworkPolicyDDL(r networkpolicy.NetworkPolicyRow, desc networkpolicy.DescribeResult) (string, error) {
	return networkpolicy.BuildCreateSQL(networkpolicy.CreateParams{
		Name:                r.Name,
		IfNotExists:         true,
		CaseSensitive:       snowflake.NeedsQuoting(r.Name),
		AllowedNetworkRules: desc.AllowedNetworkRuleList,
		BlockedNetworkRules: desc.BlockedNetworkRuleList,
		AllowedIPList:       desc.AllowedIPList,
		BlockedIPList:       desc.BlockedIPList,
		Comment:             r.Comment,
	})
}

// ReconstructExternalVolumeDDL builds a CREATE EXTERNAL VOLUME statement from
// SHOW EXTERNAL VOLUMES + DESCRIBE EXTERNAL VOLUME metadata.
func ReconstructExternalVolumeDDL(r externalvolume.ExternalVolumeRow, desc externalvolume.DescribeResult) (string, error) {
	locs := make([]externalvolume.StorageLocation, 0, len(desc.Locations))
	for _, ld := range desc.Locations {
		encType := ld.EncryptionType
		if strings.EqualFold(encType, "NONE") {
			encType = ""
		}
		locs = append(locs, externalvolume.StorageLocation{
			Name:                     ld.Name,
			StorageProvider:          ld.StorageProvider,
			StorageBaseURL:           ld.StorageBaseURL,
			StorageAwsRoleArn:        ld.StorageAwsRoleArn,
			StorageAwsAccessPointArn: ld.StorageAwsAccessPointArn,
			StorageAwsExternalId:     ld.StorageAwsExternalId,
			AzureTenantId:            ld.AzureTenantId,
			StorageEndpoint:          ld.StorageEndpoint,
			EncryptionType:           encType,
			KmsKeyId:                 ld.EncryptionKmsKeyId,
			UsePrivatelinkEndpoint:   strings.EqualFold(ld.UsePrivatelinkEndpoint, "true"),
		})
	}
	allowWrites := r.AllowWrites
	if desc.AllowWrites != "" {
		allowWrites = strings.EqualFold(desc.AllowWrites, "true")
	}
	comment := r.Comment
	if comment == "" {
		comment = desc.Comment
	}
	return externalvolume.BuildCreateSQL(externalvolume.CreateParams{
		Name:             r.Name,
		IfNotExists:      true,
		CaseSensitive:    snowflake.NeedsQuoting(r.Name),
		StorageLocations: locs,
		AllowWrites:      allowWrites,
		Comment:          comment,
	})
}

// ReconstructFailoverGroupDDL builds a CREATE FAILOVER GROUP statement from
// SHOW FAILOVER GROUPS + SHOW DATABASES/SHARES IN FAILOVER GROUP metadata.
func ReconstructFailoverGroupDDL(r failovergroup.FailoverGroupRow, objs failovergroup.ObjectsResult) (string, error) {
	if !r.IsPrimary {
		return failovergroup.BuildCreateSQL(failovergroup.CreateParams{
			Name:          r.Name,
			IfNotExists:   true,
			CaseSensitive: snowflake.NeedsQuoting(r.Name),
			AsReplica:     true,
			ReplicaOf:     r.Primary,
		})
	}
	return failovergroup.BuildCreateSQL(failovergroup.CreateParams{
		Name:                    r.Name,
		IfNotExists:             true,
		CaseSensitive:           snowflake.NeedsQuoting(r.Name),
		ObjectTypes:             r.ObjectTypes,
		AllowedDatabases:        objs.Databases,
		AllowedShares:           objs.Shares,
		AllowedIntegrationTypes: r.AllowedIntegrationTypes,
		AllowedAccounts:         r.AllowedAccounts,
		ReplicationSchedule:     r.ReplicationSchedule,
		OptimizedRefresh:        r.OptimizedRefresh,
		ErrorIntegration:        r.ErrorIntegration,
	})
}

// ReconstructReplicationGroupDDL builds a CREATE REPLICATION GROUP statement
// from SHOW REPLICATION GROUPS + SHOW DATABASES/SHARES IN REPLICATION GROUP.
func ReconstructReplicationGroupDDL(r replicationgroup.ReplicationGroupRow, objs replicationgroup.ObjectsResult) (string, error) {
	if !r.IsPrimary {
		return replicationgroup.BuildCreateSQL(replicationgroup.CreateParams{
			Name:          r.Name,
			IfNotExists:   true,
			CaseSensitive: snowflake.NeedsQuoting(r.Name),
			AsReplica:     true,
			ReplicaOf:     r.Primary,
		})
	}
	return replicationgroup.BuildCreateSQL(replicationgroup.CreateParams{
		Name:                    r.Name,
		IfNotExists:             true,
		CaseSensitive:           snowflake.NeedsQuoting(r.Name),
		ObjectTypes:             r.ObjectTypes,
		AllowedDatabases:        objs.Databases,
		AllowedShares:           objs.Shares,
		AllowedIntegrationTypes: r.AllowedIntegrationTypes,
		AllowedAccounts:         r.AllowedAccounts,
		ReplicationSchedule:     r.ReplicationSchedule,
		ErrorIntegration:        r.ErrorIntegration,
	})
}

// ReconstructConnectionDDL builds a CREATE CONNECTION statement (plus ENABLE
// FAILOVER TO ACCOUNTS for primaries with configured failover targets).
func ReconstructConnectionDDL(r sfconnection.ConnectionRow) (string, error) {
	createSQL, err := sfconnection.BuildCreateSQL(sfconnection.CreateParams{
		Name:          r.Name,
		IfNotExists:   true,
		CaseSensitive: snowflake.NeedsQuoting(r.Name),
		AsReplica:     !r.IsPrimary,
		ReplicaOf:     r.Primary,
		Comment:       r.Comment,
	})
	if err != nil {
		return "", err
	}
	if r.IsPrimary && len(r.FailoverAllowedToAccounts) > 0 {
		enableSQL, err := sfconnection.BuildEnableFailoverSQL(r.Name, r.FailoverAllowedToAccounts, false)
		if err == nil {
			return createSQL + ";\n" + enableSQL + ";", nil
		}
	}
	return createSQL + ";", nil
}

// ReconstructApplicationPackageDDL builds a CREATE APPLICATION PACKAGE statement
// from SHOW APPLICATION PACKAGES metadata.
func ReconstructApplicationPackageDDL(r nativeapp.ApplicationPackageRow) (string, error) {
	return nativeapp.BuildCreatePackageSQL(nativeapp.CreatePackageParams{
		Name:                    r.Name,
		IfNotExists:             true,
		CaseSensitive:           snowflake.NeedsQuoting(r.Name),
		Distribution:            r.Distribution,
		DataRetentionTimeInDays: r.RetentionTime,
		Comment:                 r.Comment,
	})
}

// ReconstructPostgresInstanceDDL builds a CREATE POSTGRES INSTANCE statement
// from SHOW POSTGRES INSTANCES metadata. Because SHOW POSTGRES INSTANCES does
// not expose AUTHENTICATION_AUTHORITY, the exported file carries a note calling
// out the POSTGRES default.
func ReconstructPostgresInstanceDDL(r postgresinstance.PostgresInstanceRow) (string, error) {
	ha := "FALSE"
	if r.HighAvailability {
		ha = "TRUE"
	}
	sql, err := postgresinstance.BuildCreateSQL(postgresinstance.CreateParams{
		Name:                    r.Name,
		CaseSensitive:           snowflake.NeedsQuoting(r.Name),
		ComputeFamily:           r.ComputeFamily,
		StorageSizeGB:           r.StorageSizeGB,
		AuthenticationAuthority: "POSTGRES",
		PostgresVersion:         r.PostgresVersion,
		HighAvailability:        ha,
		Comment:                 r.Comment,
	})
	if err != nil {
		return "", err
	}
	return "-- Note: AUTHENTICATION_AUTHORITY is not reported by SHOW POSTGRES INSTANCES and defaults to POSTGRES below.\n" + sql, nil
}

func hasObjectType(types []string, target string) bool {
	for _, t := range types {
		if strings.EqualFold(strings.TrimSpace(t), target) {
			return true
		}
	}
	return false
}

func hasAccountIdentity(id snowflake.AccountIdentity) bool {
	return strings.TrimSpace(id.AccountName) != "" || strings.TrimSpace(id.AccountLocator) != ""
}

// exportFailoverGroupRows reconstructs and writes SQL files for local failover
// groups. Extracted for unit testing of local filtering and ListObjects error
// handling without a live Snowflake connection.
func exportFailoverGroupRows(
	outputDir string,
	rows []failovergroup.FailoverGroupRow,
	listObjects func(name string) (failovergroup.ObjectsResult, error),
) (exported int, errs []string) {
	for _, fg := range rows {
		if !fg.IsLocal {
			continue
		}
		var objs failovergroup.ObjectsResult
		if fg.IsPrimary {
			var err error
			objs, err = listObjects(fg.Name)
			if err != nil {
				errs = append(errs, fmt.Sprintf("failover group %s objects: %v", fg.Name, err))
				continue
			}
			var missing []string
			if hasObjectType(fg.ObjectTypes, "DATABASES") && objs.DatabasesError != "" {
				missing = append(missing, "databases: "+objs.DatabasesError)
			}
			if hasObjectType(fg.ObjectTypes, "SHARES") && objs.SharesError != "" {
				missing = append(missing, "shares: "+objs.SharesError)
			}
			if len(missing) > 0 {
				errs = append(errs, fmt.Sprintf("failover group %s: incomplete object list (%s)", fg.Name, strings.Join(missing, "; ")))
				continue
			}
		}
		src, err := ReconstructFailoverGroupDDL(fg, objs)
		if err != nil {
			errs = append(errs, fmt.Sprintf("failover group %s: %v", fg.Name, err))
			continue
		}
		if writeErr := writeAccountSQL(outputDir, "failover_groups", fg.Name, src); writeErr != nil {
			errs = append(errs, fmt.Sprintf("write failover group %s: %v", fg.Name, writeErr))
			continue
		}
		exported++
	}
	return exported, errs
}

// exportReplicationGroupRows reconstructs and writes SQL files for local
// replication groups. Extracted for unit testing without a live connection.
func exportReplicationGroupRows(
	outputDir string,
	rows []replicationgroup.ReplicationGroupRow,
	listObjects func(name string) (replicationgroup.ObjectsResult, error),
) (exported int, errs []string) {
	for _, rg := range rows {
		if !rg.IsLocal {
			continue
		}
		var objs replicationgroup.ObjectsResult
		if rg.IsPrimary {
			var err error
			objs, err = listObjects(rg.Name)
			if err != nil {
				errs = append(errs, fmt.Sprintf("replication group %s objects: %v", rg.Name, err))
				continue
			}
			var missing []string
			if hasObjectType(rg.ObjectTypes, "DATABASES") && objs.DatabasesError != "" {
				missing = append(missing, "databases: "+objs.DatabasesError)
			}
			if hasObjectType(rg.ObjectTypes, "SHARES") && objs.SharesError != "" {
				missing = append(missing, "shares: "+objs.SharesError)
			}
			if len(missing) > 0 {
				errs = append(errs, fmt.Sprintf("replication group %s: incomplete object list (%s)", rg.Name, strings.Join(missing, "; ")))
				continue
			}
		}
		src, err := ReconstructReplicationGroupDDL(rg, objs)
		if err != nil {
			errs = append(errs, fmt.Sprintf("replication group %s: %v", rg.Name, err))
			continue
		}
		if writeErr := writeAccountSQL(outputDir, "replication_groups", rg.Name, src); writeErr != nil {
			errs = append(errs, fmt.Sprintf("write replication group %s: %v", rg.Name, writeErr))
			continue
		}
		exported++
	}
	return exported, errs
}

// exportConnectionRows reconstructs and writes SQL files for local Client
// Redirect connections. Extracted for unit testing without a live connection.
func exportConnectionRows(outputDir string, rows []sfconnection.ConnectionRow) (exported int, errs []string) {
	for _, conn := range rows {
		if !conn.IsLocal {
			continue
		}
		src, err := ReconstructConnectionDDL(conn)
		if err != nil {
			errs = append(errs, fmt.Sprintf("connection %s: %v", conn.Name, err))
			continue
		}
		if writeErr := writeAccountSQL(outputDir, "connections", conn.Name, src); writeErr != nil {
			errs = append(errs, fmt.Sprintf("write connection %s: %v", conn.Name, writeErr))
			continue
		}
		exported++
	}
	return exported, errs
}

// ReconstructProvisionedThroughputDDL builds a CREATE PROVISIONED THROUGHPUT
// statement from SHOW PROVISIONED THROUGHPUT metadata.
func ReconstructProvisionedThroughputDDL(r provisionedthroughput.ProvisionedThroughputRow) (string, error) {
	return provisionedthroughput.BuildCreateSQL(provisionedthroughput.CreateParams{
		Name:          r.Name,
		CaseSensitive: snowflake.NeedsQuoting(r.Name),
		CloudProvider: r.CloudProvider,
		Model:         r.Model,
		PTUs:          r.PTUs,
		TermStart:     r.TermStart,
		TermEnd:       r.TermEnd,
	})
}

// ExportAccountObjects exports all accessible account-level objects as SQL
// files under <outputDir>/_account/<kind>/.
func ExportAccountObjects(ctx context.Context, client *snowflake.Client, outputDir string) (AccountExportResult, error) {
	result := AccountExportResult{Errors: []string{}}

	// ── Roles ────────────────────────────────────────────────────────────────
	if roles, err := client.ListRoles(ctx); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list roles: %v", err))
	} else {
		for _, role := range roles {
			src, err := client.GetRoleDDL(ctx, role)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("role %s: %v", role, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "roles", role, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write role %s: %v", role, writeErr))
				continue
			}
			result.Roles++
		}
	}

	// ── Warehouses ───────────────────────────────────────────────────────────
	if warehouses, err := client.ListWarehouses(ctx); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list warehouses: %v", err))
	} else {
		for _, wh := range warehouses {
			src, err := client.GetWarehouseDDL(ctx, wh)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("warehouse %s: %v", wh, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "warehouses", wh, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write warehouse %s: %v", wh, writeErr))
				continue
			}
			result.Warehouses++
		}
	}

	// ── Users ────────────────────────────────────────────────────────────────
	if users, err := client.ListUsers(ctx); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list users: %v", err))
	} else {
		for _, u := range users {
			src, err := client.GetUserDDL(ctx, u.Name)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("user %s: %v", u.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "users", u.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write user %s: %v", u.Name, writeErr))
				continue
			}
			result.Users++
		}
	}

	// ── Resource Monitors ────────────────────────────────────────────────────
	if monitors, err := resourcemonitor.List(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list resource monitors: %v", err))
	} else {
		for _, rm := range monitors {
			src, err := ReconstructResourceMonitorDDL(rm)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("resource monitor %s: %v", rm.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "resource_monitors", rm.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write resource monitor %s: %v", rm.Name, writeErr))
				continue
			}
			result.ResourceMonitors++
		}
	}

	// ── Network Policies ─────────────────────────────────────────────────────
	if policies, err := networkpolicy.List(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list network policies: %v", err))
	} else {
		for _, np := range policies {
			desc, err := networkpolicy.Describe(ctx, client, np.Name)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("network policy %s: %v", np.Name, err))
				continue
			}
			src, err := ReconstructNetworkPolicyDDL(np, desc)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("network policy %s: %v", np.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "network_policies", np.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write network policy %s: %v", np.Name, writeErr))
				continue
			}
			result.NetworkPolicies++
		}
	}

	// ── External Volumes ─────────────────────────────────────────────────────
	if vols, err := externalvolume.List(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list external volumes: %v", err))
	} else {
		for _, ev := range vols {
			desc, err := externalvolume.Describe(ctx, client, ev.Name)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("external volume %s: %v", ev.Name, err))
				continue
			}
			src, err := ReconstructExternalVolumeDDL(ev, desc)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("external volume %s: %v", ev.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "external_volumes", ev.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write external volume %s: %v", ev.Name, writeErr))
				continue
			}
			result.ExternalVolumes++
		}
	}

	// ── Integrations (via GET_DDL where Snowflake supports it) ───────────────
	if intRes, err := client.Execute(ctx, "SHOW INTEGRATIONS"); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list integrations: %v", err))
	} else if intRes != nil {
		nameIdx := snowflake.ColIdx(intRes.Columns, "name")
		for _, row := range intRes.Rows {
			name := snowflake.Cell(row, nameIdx)
			if name == "" {
				continue
			}
			src, err := client.GetObjectDDL(ctx, "", "", "INTEGRATION", name, "")
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("integration %s: %v", name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "integrations", name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write integration %s: %v", name, writeErr))
				continue
			}
			result.Integrations++
		}
	}

	// ── Org-wide local-filtered objects (Failover Groups, Replication Groups, Connections) ──
	// Resolve the connected account identity explicitly so we never silently
	// skip all org-wide rows when CURRENT_ACCOUNT_NAME/LOCATOR cannot be queried.
	acctID, acctIDErr := client.CurrentAccountIdentity(ctx)
	if acctIDErr != nil || !hasAccountIdentity(acctID) {
		if acctIDErr != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("resolve account identity (skipping failover groups, replication groups, connections): %v", acctIDErr))
		} else {
			result.Errors = append(result.Errors, "resolve account identity returned empty identity (skipping failover groups, replication groups, connections)")
		}
	} else {
		// ── Failover Groups (local account only; reconstructed directly) ─────
		if fgs, err := failovergroup.List(ctx, client); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("list failover groups: %v", err))
		} else {
			fgs = failovergroup.MarkLocalRows(fgs, acctID)
			n, errs := exportFailoverGroupRows(outputDir, fgs, func(name string) (failovergroup.ObjectsResult, error) {
				return failovergroup.ListObjects(ctx, client, name)
			})
			result.FailoverGroups += n
			result.Errors = append(result.Errors, errs...)
		}

		// ── Replication Groups (local account only; reconstructed directly) ──
		if rgs, err := replicationgroup.List(ctx, client); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("list replication groups: %v", err))
		} else {
			rgs = replicationgroup.MarkLocalRows(rgs, acctID)
			n, errs := exportReplicationGroupRows(outputDir, rgs, func(name string) (replicationgroup.ObjectsResult, error) {
				return replicationgroup.ListObjects(ctx, client, name)
			})
			result.ReplicationGroups += n
			result.Errors = append(result.Errors, errs...)
		}

		// ── Connections (local account only) ─────────────────────────────────
		if conns, err := sfconnection.List(ctx, client); err != nil {
			result.Errors = append(result.Errors, fmt.Sprintf("list connections: %v", err))
		} else {
			conns = sfconnection.MarkLocalRows(conns, acctID)
			n, errs := exportConnectionRows(outputDir, conns)
			result.Connections += n
			result.Errors = append(result.Errors, errs...)
		}
	}

	// ── Application Packages ─────────────────────────────────────────────────
	if pkgs, err := nativeapp.ListPackages(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list application packages: %v", err))
	} else {
		for _, pkg := range pkgs {
			src, err := ReconstructApplicationPackageDDL(pkg)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("application package %s: %v", pkg.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "application_packages", pkg.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write application package %s: %v", pkg.Name, writeErr))
				continue
			}
			result.ApplicationPackages++
		}
	}

	// ── Postgres Instances ───────────────────────────────────────────────────
	if pgList, err := postgresinstance.List(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list postgres instances: %v", err))
	} else {
		for _, pg := range pgList {
			src, err := ReconstructPostgresInstanceDDL(pg)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("postgres instance %s: %v", pg.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "postgres_instances", pg.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write postgres instance %s: %v", pg.Name, writeErr))
				continue
			}
			result.PostgresInstances++
		}
	}

	// ── Provisioned Throughput ───────────────────────────────────────────────
	if ptus, err := provisionedthroughput.List(ctx, client); err != nil {
		result.Errors = append(result.Errors, fmt.Sprintf("list provisioned throughput: %v", err))
	} else {
		for _, ptu := range ptus {
			src, err := ReconstructProvisionedThroughputDDL(ptu)
			if err != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("provisioned throughput %s: %v", ptu.Name, err))
				continue
			}
			if writeErr := writeAccountSQL(outputDir, "provisioned_throughput", ptu.Name, src); writeErr != nil {
				result.Errors = append(result.Errors, fmt.Sprintf("write provisioned throughput %s: %v", ptu.Name, writeErr))
				continue
			}
			result.ProvisionedThroughput++
		}
	}

	return result, nil
}
