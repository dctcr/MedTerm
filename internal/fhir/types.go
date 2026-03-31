package fhir

type CapabilityInfo struct {
	FHIRVersion  string
	SoftwareName string
}

type capabilityStatement struct {
	FHIRVersion string `json:"fhirVersion"`
	Software    struct {
		Name string `json:"name"`
	} `json:"software"`
}

// Minimal structs to parse a ValueSet expansion response
type valueSetExpandResponse struct {
	ResourceType string `json:"resourceType"`
	Expansion    struct {
		Contains []struct {
			System  string `json:"system"`
			Code    string `json:"code"`
			Display string `json:"display"`
		} `json:"contains"`
	} `json:"expansion"`
}

type ValueSetExpansion struct {
	Contains []Concept
}

type Concept struct {
	System  string
	Code    string
	Display string
}

// Minimal structs to parse a Parameters response (used by $lookup)
type parameters struct {
	ResourceType string `json:"resourceType"`
	Parameter    []struct {
		Name        string `json:"name"`
		ValueString string `json:"valueString,omitempty"`
		ValueCode   string `json:"valueCode,omitempty"`
	} `json:"parameter"`
}

type LookupResult struct {
	System     string
	Code       string
	Display    string
	Definition string
}
