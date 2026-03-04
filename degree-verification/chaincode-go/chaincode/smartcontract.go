package chaincode

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/hyperledger/fabric-contract-api-go/v2/contractapi"
)

// SmartContract implements degree verification logic
type SmartContract struct {
	contractapi.Contract
}

// DegreeStatus represents the verification state of a degree
type DegreeStatus string

const (
	StatusSubmitted DegreeStatus = "SUBMITTED"
	StatusUniApproved DegreeStatus = "UNI_APPROVED"
	StatusUniRejected DegreeStatus = "UNI_REJECTED"
	StatusHESVerified DegreeStatus = "HES_VERIFIED"
)

// DegreeRecord represents a single degree verification record
// Fields are ordered alphabetically for deterministic JSON encoding
type DegreeRecord struct {
	DegreeID       string       `json:"degreeId"`
	DocsHash       string       `json:"docsHash"`
	HESVerifiedAt  string       `json:"hesVerifiedAt"`
	Program        string       `json:"program"`
	Status         DegreeStatus `json:"status"`
	UniConfirmedAt string       `json:"uniConfirmedAt"`
	UniversityID   string       `json:"universityId"`
	UserKey        string       `json:"userKey"`
	Year           int          `json:"year"`
}

// InitLedger is optional and left empty here
func (s *SmartContract) InitLedger(ctx contractapi.TransactionContextInterface) error {
	return nil
}

// SubmitDegree is called by or on behalf of the user (via HES portal)
// degreeID is a unique ID for this degree (e.g. uuid)
// userKey is the user identity key used by employers to look up status
// universityID identifies the university expected to confirm the degree
// docsHash is a hash of the off-chain documents bundle
func (s *SmartContract) SubmitDegree(ctx contractapi.TransactionContextInterface, degreeID, userKey, universityID, program string, year int, docsHash string) error {
	exists, err := s.degreeExists(ctx, degreeID)
	if err != nil {
		return err
	}
	if exists {
		return fmt.Errorf("degree %s already exists", degreeID)
	}

	record := DegreeRecord{
		DegreeID:       degreeID,
		DocsHash:       docsHash,
		HESVerifiedAt:  "",
		Program:        program,
		Status:         StatusSubmitted,
		UniConfirmedAt: "",
		UniversityID:   universityID,
		UserKey:        userKey,
		Year:           year,
	}

	bytes, err := json.Marshal(record)
	if err != nil {
		return err
	}

	return ctx.GetStub().PutState(degreeID, bytes)
}

// UniversityConfirm is called by the university to approve or reject a degree
func (s *SmartContract) UniversityConfirm(ctx contractapi.TransactionContextInterface, degreeID string, approve bool) error {
	record, err := s.readDegree(ctx, degreeID)
	if err != nil {
		return err
	}

	now := time.Now().UTC().Format(time.RFC3339)
	if approve {
		record.Status = StatusUniApproved
		record.UniConfirmedAt = now
	} else {
		record.Status = StatusUniRejected
		record.UniConfirmedAt = now
	}

	bytes, err := json.Marshal(record)
	if err != nil {
		return err
	}

	return ctx.GetStub().PutState(degreeID, bytes)
}

// HESMarkVerified is called by HES once university has approved
func (s *SmartContract) HESMarkVerified(ctx contractapi.TransactionContextInterface, degreeID string) error {
	record, err := s.readDegree(ctx, degreeID)
	if err != nil {
		return err
	}

	if record.Status != StatusUniApproved {
		return fmt.Errorf("degree %s is not approved by university; current status=%s", degreeID, record.Status)
	}

	record.Status = StatusHESVerified
	record.HESVerifiedAt = time.Now().UTC().Format(time.RFC3339)

	bytes, err := json.Marshal(record)
	if err != nil {
		return err
	}

	return ctx.GetStub().PutState(degreeID, bytes)
}

// GetDegreeByID returns a degree record by its ID
func (s *SmartContract) GetDegreeByID(ctx contractapi.TransactionContextInterface, degreeID string) (*DegreeRecord, error) {
	return s.readDegree(ctx, degreeID)
}

// GetDegreesByUserKey returns all degrees for a given userKey
func (s *SmartContract) GetDegreesByUserKey(ctx contractapi.TransactionContextInterface, userKey string) ([]*DegreeRecord, error) {
	resultsIterator, err := ctx.GetStub().GetStateByRange("", "")
	if err != nil {
		return nil, err
	}
	defer resultsIterator.Close()

	var degrees []*DegreeRecord
	for resultsIterator.HasNext() {
		queryResponse, err := resultsIterator.Next()
		if err != nil {
			return nil, err
		}

		var record DegreeRecord
		if err := json.Unmarshal(queryResponse.Value, &record); err != nil {
			return nil, err
		}

		if record.UserKey == userKey {
			copy := record
			degrees = append(degrees, &copy)
		}
	}

	return degrees, nil
}

func (s *SmartContract) degreeExists(ctx contractapi.TransactionContextInterface, degreeID string) (bool, error) {
	bytes, err := ctx.GetStub().GetState(degreeID)
	if err != nil {
		return false, fmt.Errorf("failed to read from world state: %v", err)
	}
	return bytes != nil, nil
}

func (s *SmartContract) readDegree(ctx contractapi.TransactionContextInterface, degreeID string) (*DegreeRecord, error) {
	bytes, err := ctx.GetStub().GetState(degreeID)
	if err != nil {
		return nil, fmt.Errorf("failed to read from world state: %v", err)
	}
	if bytes == nil {
		return nil, fmt.Errorf("degree %s does not exist", degreeID)
	}

	var record DegreeRecord
	if err := json.Unmarshal(bytes, &record); err != nil {
		return nil, err
	}
	return &record, nil
}

