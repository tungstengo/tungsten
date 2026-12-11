# Runs the demo with the directory split by city (Config.Tenancy): each city
# is a workspace picked under the brand in the sidebar.
$env:DEMO_TENANCY = '1'
& "$PSScriptRoot\admin-demo.ps1" -SkipUI
