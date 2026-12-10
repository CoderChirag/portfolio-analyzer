package utils

// NotIn returns keys from m2 which does not exist in m1 in []key and map[key]value format
func NotIn[K comparable, V, VV any](m1 map[K]V, m2 map[K]VV) ([]K, map[K]VV) {
	missingKeys := []K{}
	missing := map[K]VV{}
	for k, v := range m2 {
		if _, exists := m1[k]; !exists {
			missingKeys = append(missingKeys, k)
			missing[k] = v
		}
	}
	return missingKeys, missing
}
