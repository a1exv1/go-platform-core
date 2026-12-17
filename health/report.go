package health

// Report — результат пробы.
type Report struct {
	// OK — итоговый статус: все обязательные проверки прошли.
	OK bool
	// Checks — результаты по именам проверок. Не nil.
	Checks map[string]CheckResult
}

// CheckResult — результат одной проверки.
type CheckResult struct {
	// Err — nil, если проверка прошла.
	Err error
	// Optional — проверка видна в отчёте, но не влияет на Report.OK.
	Optional bool
}
