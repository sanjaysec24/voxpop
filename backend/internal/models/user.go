package models

import (
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
)

type User struct {
	ID                 bson.ObjectID `bson:"_id,omitempty" json:"id"`
	Name               string        `bson:"name" json:"name"`
	Email              string        `bson:"email" json:"email"`
	PasswordHash       string        `bson:"password_hash" json:"-"`
	Role               string        `bson:"role,omitempty" json:"role"`
	Headline           string        `bson:"headline,omitempty" json:"headline"`
	RegistrationNumber string        `bson:"registration_number,omitempty" json:"registrationNumber"`
	Department         string        `bson:"department,omitempty" json:"department"`
	AcademicYear       string        `bson:"academic_year,omitempty" json:"academicYear"`
	ResidentialStatus  string        `bson:"residential_status,omitempty" json:"residentialStatus"`
	Gender             string        `bson:"gender,omitempty" json:"gender"`
	Bio                string        `bson:"bio,omitempty" json:"bio"`
	Skills             []string      `bson:"skills,omitempty" json:"skills"`
	AvatarURL          string        `bson:"avatar_url,omitempty" json:"avatarUrl"`
	CoverURL           string        `bson:"cover_url,omitempty" json:"coverUrl"`
	CreatedAt          time.Time     `bson:"created_at" json:"createdAt"`
	UpdatedAt          time.Time     `bson:"updated_at" json:"updatedAt"`
}

type ProfileCompleteness struct {
	Completed  int `json:"completed"`
	Total      int `json:"total"`
	Percentage int `json:"percentage"`
}

type UserProfileResponse struct {
	User
	Completeness ProfileCompleteness `json:"completeness"`
}

type UpdateProfileRequest struct {
	Name               string   `json:"name"`
	Role               string   `json:"role"`
	Headline           string   `json:"headline"`
	RegistrationNumber string   `json:"registrationNumber"`
	Department         string   `json:"department"`
	AcademicYear       string   `json:"academicYear"`
	ResidentialStatus  string   `json:"residentialStatus"`
	Gender             string   `json:"gender"`
	Bio                string   `json:"bio"`
	Skills             []string `json:"skills"`
	AvatarURL          string   `json:"avatarUrl"`
	CoverURL           string   `json:"coverUrl"`
}
