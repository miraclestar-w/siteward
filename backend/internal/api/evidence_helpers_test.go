package api

import "dcim/internal/report"

type bundleFileEntry = report.BundleFileEntry

func encodeSafeCSVBytes(headers []string, rows [][]string) []byte {
	return report.EncodeSafeCSVBytes(headers, rows)
}
func buildEvidenceBundleZIP(month, actor, scope string, files []bundleFileEntry) ([]byte, error) {
	return report.BuildEvidenceBundleZIP(month, actor, scope, files)
}
