package validator

import (
	"fmt"
	"regexp"
	"unicode"
)

type ValidationError struct {
	Field   string
	Message string
}

type ValidationErrors []ValidationError

func (ve ValidationErrors) Error() string {
	if len(ve) == 0 {
		return "validation error"
	}
	return ve[0].Message
}

func (ve ValidationErrors) Add(field, message string) ValidationErrors {
	return append(ve, ValidationError{Field: field, Message: message})
}

// ValidateEmail checks email format
func ValidateEmail(email string) string {
	if email == "" {
		return "Email is required"
	}
	const pattern = `^[a-zA-Z0-9._%+-]+@[a-zA-Z0-9.-]+\.[a-zA-Z]{2,}$`
	if !regexp.MustCompile(pattern).MatchString(email) {
		return "Invalid email format"
	}
	return ""
}

// ValidatePassword enforces strong password requirements
func ValidatePassword(password string) string {
	if password == "" {
		return "Password is required"
	}
	if len(password) < 12 {
		return "Password must be at least 12 characters"
	}
	if len(password) > 128 {
		return "Password must be at most 128 characters"
	}

	hasUpper := false
	hasLower := false
	hasDigit := false
	hasSpecial := false

	for _, ch := range password {
		switch {
		case unicode.IsUpper(ch):
			hasUpper = true
		case unicode.IsLower(ch):
			hasLower = true
		case unicode.IsDigit(ch):
			hasDigit = true
		case unicode.IsPunct(ch) || unicode.IsSymbol(ch):
			hasSpecial = true
		}
	}

	if !hasUpper {
		return "Password must contain at least one uppercase letter"
	}
	if !hasLower {
		return "Password must contain at least one lowercase letter"
	}
	if !hasDigit {
		return "Password must contain at least one digit"
	}
	if !hasSpecial {
		return "Password must contain at least one special character"
	}

	return ""
}

// ValidatePasswordMatch checks if two passwords match
func ValidatePasswordMatch(password, confirm string) string {
	if password != confirm {
		return "Passwords do not match"
	}
	return ""
}

// ValidateName checks if name is valid
func ValidateName(name string, fieldName string) string {
	if name == "" {
		return fmt.Sprintf("%s is required", fieldName)
	}
	if len(name) < 2 {
		return fmt.Sprintf("%s must be at least 2 characters", fieldName)
	}
	if len(name) > 100 {
		return fmt.Sprintf("%s must be at most 100 characters", fieldName)
	}
	return ""
}

// ValidateCompanyName checks company name
func ValidateCompanyName(name string) string {
	if name == "" {
		return "Company name is required"
	}
	if len(name) < 2 {
		return "Company name must be at least 2 characters"
	}
	if len(name) > 255 {
		return "Company name must be at most 255 characters"
	}
	return ""
}

// ValidateString checks string length
func ValidateString(value string, fieldName string, minLen, maxLen int) string {
	if value == "" {
		return fmt.Sprintf("%s is required", fieldName)
	}
	if len(value) < minLen {
		return fmt.Sprintf("%s must be at least %d characters", fieldName, minLen)
	}
	if len(value) > maxLen {
		return fmt.Sprintf("%s must be at most %d characters", fieldName, maxLen)
	}
	return ""
}

// ValidateSignup validates signup request
func ValidateSignup(email, password, firstName, lastName, company string) ValidationErrors {
	var errs ValidationErrors

	if err := ValidateEmail(email); err != "" {
		errs = errs.Add("email", err)
	}
	if err := ValidatePassword(password); err != "" {
		errs = errs.Add("password", err)
	}
	if err := ValidateName(firstName, "First name"); err != "" {
		errs = errs.Add("first_name", err)
	}
	if err := ValidateName(lastName, "Last name"); err != "" {
		errs = errs.Add("last_name", err)
	}
	if err := ValidateCompanyName(company); err != "" {
		errs = errs.Add("company_name", err)
	}

	return errs
}

// ValidateResetPassword validates password reset
func ValidateResetPassword(password, confirm string) ValidationErrors {
	var errs ValidationErrors

	if err := ValidatePassword(password); err != "" {
		errs = errs.Add("password", err)
	}
	if err := ValidatePasswordMatch(password, confirm); err != "" {
		errs = errs.Add("password_confirm", err)
	}

	return errs
}
