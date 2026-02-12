package idp

type Citizen struct {
	Sub       string `json:"sub"`
	Name      string `json:"name"`
	BirthDate string `json:"birthdate"`
	Gender    string `json:"gender"`
}

var MockCitizens = map[string]Citizen{
	"fayda_8822_9911": {Sub: "fayda_8822_9911", Name: "Abebe Bikila", BirthDate: "1990-01-01", Gender: "M"},
	"fayda_4433_2211": {Sub: "fayda_4433_2211", Name: "Selamawit Tesfaye", BirthDate: "1995-05-12", Gender: "F"},
}
