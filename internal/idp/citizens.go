package idp

type Citizen struct {
	Sub       string `json:"sub"`
	Name      string `json:"name"`
	BirthDate string `json:"birthdate"`
	Gender    string `json:"gender"`
	Role      string `json:"role"` // RBAC: CITIZEN or FIN_ADMIN
	// Score hint (used only by simulator UI — not stored in real eSignet)
	ScoreHint string `json:"score_hint,omitempty"`
}

var MockCitizens = map[string]Citizen{
	// ── Regular Citizens ──────────────────────────────────────────────────────
	// High score — long-standing telecom & utility payer
	"fayda_8822_9911": {
		Sub: "fayda_8822_9911", Name: "Abebe Bikila",
		BirthDate: "1990-01-01", Gender: "M", Role: "CITIZEN",
		ScoreHint: "~680",
	},
	// Medium score — newer account, moderate usage
	"fayda_4433_2211": {
		Sub: "fayda_4433_2211", Name: "Selamawit Tesfaye",
		BirthDate: "1995-05-12", Gender: "F", Role: "CITIZEN",
		ScoreHint: "~520",
	},
	// Low score — thin file, short tenure, young user
	"fayda_7755_3322": {
		Sub: "fayda_7755_3322", Name: "Dawit Mulugeta",
		BirthDate: "2000-03-20", Gender: "M", Role: "CITIZEN",
		ScoreHint: "~350",
	},
	// Excellent score — long history, zero defaults
	"fayda_6644_1100": {
		Sub: "fayda_6644_1100", Name: "Tigist Haile",
		BirthDate: "1988-09-15", Gender: "F", Role: "CITIZEN",
		ScoreHint: "~820",
	},

	// ── Admin ─────────────────────────────────────────────────────────────────
	"fayda_admin_001": {
		Sub: "fayda_admin_001", Name: "Kalkidan (NBE Audit)",
		BirthDate: "1985-08-20", Gender: "F", Role: "FIN_ADMIN",
	},
}

// MockCodeMap maps simulator auth codes → citizen subs.
// Used by the token endpoint to look up which citizen to issue a token for.
var MockCodeMap = map[string]string{
	"mock_auth_code_for_abebe":     "fayda_8822_9911",
	"mock_auth_code_for_selamawit": "fayda_4433_2211",
	"mock_auth_code_for_dawit":     "fayda_7755_3322",
	"mock_auth_code_for_tigist":    "fayda_6644_1100",
	"mock_auth_code_for_admin":     "fayda_admin_001",
}
