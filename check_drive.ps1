$d = Get-CimInstance Win32_LogicalDisk -Filter "DeviceID='M:'"
$d | Select-Object DeviceID, DriveType, ProviderName, VolumeName, Size | Format-List
Write-Output "--- subst ---"
cmd /c subst
Write-Output "--- fsutil reparse ---"
cmd /c "fsutil reparsepoint query M:\"
