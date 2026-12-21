package httpx

import "odea/shared/apiv3"

// LaunchResultJSON aliases apiv3.LaunchResult so server and connector share
// the exact wire shape.
type LaunchResultJSON = apiv3.LaunchResult

// LevelFallbackJSON aliases apiv3.LevelFallbackDetail so server and connector
// share the exact wire shape.
type LevelFallbackJSON = apiv3.LevelFallbackDetail
