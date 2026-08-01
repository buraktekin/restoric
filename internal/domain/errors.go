package domain

import "errors"

// ErrInvalidFingerprint indicates that a fingerprint is empty or malformed.
var ErrInvalidFingerprint = errors.New("invalid fingerprint")

// ErrInvalidArtifact indicates that an artifact has invalid required fields.
var ErrInvalidArtifact = errors.New("invalid artifact")

// ErrInvalidAssessment indicates that an assessment has invalid required fields.
var ErrInvalidAssessment = errors.New("invalid assessment")

// ErrInvalidEvidence indicates that evidence has invalid required fields.
var ErrInvalidEvidence = errors.New("invalid evidence")

// ErrInvalidFinding indicates that a finding has invalid required fields.
var ErrInvalidFinding = errors.New("invalid finding")
