package migrations

import "go.laravel.com/db"

var All = []db.Migration{
	{Name: "0001_01_01_000000_create_users_table", Run: createUsersTable},
	{Name: "0001_01_01_000001_create_cache_table", Run: createCacheTable},
	{Name: "0001_01_01_000002_create_jobs_table", Run: createJobsTable},
	{Name: "2026_12_05_000000_create_directory_tables", Run: createDirectoryTables},
	{Name: "2026_12_05_000001_add_company_details", Run: addCompanyDetails},
	{Name: "2026_12_05_000002_add_role_to_users", Run: addRoleToUsers},
	{Name: "2026_12_05_000003_create_amenities_tables", Run: createAmenitiesTables},
	{Name: "2026_12_05_000004_add_company_service", Run: addCompanyService},
	{Name: "2026_12_05_000005_add_company_media", Run: addCompanyMedia},
	{Name: "2026_12_05_000006_add_company_branches", Run: addCompanyBranches},
	{Name: "2026_12_06_000007_index_companies", Run: indexCompanies},
	{Name: "2026_12_06_000008_index_live_companies", Run: indexLiveCompanies},
	{Name: "2026_12_06_000009_add_company_orders", Run: addCompanyOrders},
	{Name: "2026_12_16_000010_index_companies_on_postgres", Run: indexCompaniesOnPostgres},
	{Name: "2026_12_25_000011_index_company_totals", Run: indexCompanyTotals},
}
