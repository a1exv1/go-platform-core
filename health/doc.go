// Package health реализует пробы Kubernetes (live, ready, startup) и
// программный API здоровья для других транспортов (grpchealth, тесты).
//
// Состояние запуска переключают хуки lifecycle:
//
//	app := lifecycle.New(
//	    lifecycle.OnStarted(hl.MarkStarted),
//	    lifecycle.OnShutdown(hl.MarkShuttingDown),
//	)
//
// Транспорт с подпиской на статус (Watch в grpc.health.v1) ждёт канал
// [Health.ShuttingDown], а не опрашивает Ready: канал закрывается при
// MarkShuttingDown, до паузы drain.
//
// HTTP-хендлеры отвечают в формате kube-apiserver: тело ok/fail, а с
// параметром ?verbose — построчно по проверкам. Ошибки проверок видны
// только с ?verbose и выводятся как есть: ошибка драйвера может содержать
// хост и пользователя, поэтому пробы публикуются только на внутреннем порту.
// В лог пишется только смена состояния проверки.
//
// Одновременные пробы (kubelet, балансировщик, мониторинг) получают результат
// одного запуска проверки. Таймаут проверки по умолчанию — 800ms, меньше
// timeoutSeconds пробы Kubernetes по умолчанию (1s).
package health
