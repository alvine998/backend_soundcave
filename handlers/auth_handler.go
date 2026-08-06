package handlers

import (
	"backend_soundcave/models"
	"backend_soundcave/utils"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/api/idtoken"
	"gorm.io/gorm"
)

// RegisterRequest struct untuk request register
type RegisterRequest struct {
	FullName string `json:"full_name" validate:"required"`
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required,min=6"`
	Phone    string `json:"phone"`
	Role     string `json:"role"` // Optional: user (default), admin, premium, independent, label
}

// LoginRequest struct untuk request login
type LoginRequest struct {
	Email    string `json:"email" validate:"required,email"`
	Password string `json:"password" validate:"required"`
}

// GoogleAuthRequest struct untuk request Google Auth
type GoogleAuthRequest struct {
	IDToken string `json:"id_token" validate:"required"`
}

// RegisterHandler menangani registrasi user baru
// @Summary      Register new user
// @Description  Register a new user account. Role defaults to "user" if not specified. Allowed roles: user, admin, premium, independent, label
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      RegisterRequest  true  "Register Request"
// @Success      201      {object}  map[string]interface{}
// @Failure      400      {object}  map[string]interface{}
// @Failure      409      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Router       /auth/register [post]
func RegisterHandler(c *fiber.Ctx, db *gorm.DB) error {
	var req RegisterRequest

	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Gagal parse request body",
			"error":   err.Error(),
		})
	}

	// Validasi field required
	if req.FullName == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Field full_name wajib diisi",
		})
	}

	if req.Email == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Field email wajib diisi",
		})
	}

	if req.Password == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Field password wajib diisi",
		})
	}

	if len(req.Password) < 6 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Password minimal 6 karakter",
		})
	}

	// Validasi email sudah ada
	var existingUser models.User
	if err := db.Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
		return c.Status(fiber.StatusConflict).JSON(fiber.Map{
			"success": false,
			"message": "Email sudah terdaftar",
		})
	}

	// Hash password
	hashedPassword, err := bcrypt.GenerateFromPassword([]byte(req.Password), bcrypt.DefaultCost)
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal hash password",
			"error":   err.Error(),
		})
	}

	// Buat user baru
	var phone *string
	if req.Phone != "" {
		phone = &req.Phone
	}

	// Tentukan role, default "user"
	userRole := models.RoleUser
	if req.Role != "" {
		switch models.Role(req.Role) {
		case models.RoleUser, models.RoleAdmin, models.RolePremium, models.RoleIndependent, models.RoleLabel:
			userRole = models.Role(req.Role)
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": "Role tidak valid. Pilihan: user, admin, premium, independent, label",
			})
		}
	}

	hashedPasswordStr := string(hashedPassword)
	user := models.User{
		FullName: req.FullName,
		Email:    req.Email,
		Password: &hashedPasswordStr,
		Phone:    phone,
		Role:     userRole,
	}

	if err := db.Create(&user).Error; err != nil {
		// Log error untuk debugging
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal membuat user",
			"error":   err.Error(),
		})
	}

	// Jika role adalah independent, buat record artist juga
	if userRole == models.RoleIndependent {
		artist := models.Artist{
			RefUserID: &user.ID,
			Name:      user.FullName,
			Email:     user.Email,
			Phone:     user.Phone,
			Bio:       "Independent Artist", // Default bio karena field bio di model artist not null
		}
		if err := db.Create(&artist).Error; err != nil {
			// Jika gagal buat artist, kita log saja tapi tetap anggap register user berhasil
			// Atau bisa juga di-rollback, tapi register user sudah sukses di DB
			fmt.Printf("Gagal membuat record artist untuk user %d: %v\n", user.ID, err)
		}
	}

	// Return user data tanpa token (user perlu login terpisah untuk mendapatkan token)
	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "Registrasi berhasil. Silakan login untuk mendapatkan token.",
		"data":    user,
	})
}

// LoginHandler menangani login user
// @Summary      User login
// @Description  Login with email and password to get JWT token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      LoginRequest  true  "Login Request"
// @Success      200      {object}  map[string]interface{}
// @Failure      400      {object}  map[string]interface{}
// @Failure      401      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Router       /auth/login [post]
func LoginHandler(c *fiber.Ctx, db *gorm.DB) error {
	var req LoginRequest

	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Gagal parse request body",
			"error":   err.Error(),
		})
	}

	// Cari user by email
	var user models.User
	if err := db.Where("email = ?", req.Email).First(&user).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Email atau password salah",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal mengambil data user",
			"error":   err.Error(),
		})
	}

	// Verifikasi password
	if user.Password == nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "User ini menggunakan Google Auth. Silakan login dengan Google",
		})
	}

	if err := bcrypt.CompareHashAndPassword([]byte(*user.Password), []byte(req.Password)); err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Email atau password salah",
		})
	}

	// Generate JWT token
	token, err := utils.GenerateToken(user.ID, user.Email, string(user.Role))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal generate token",
			"error":   err.Error(),
		})
	}

	// Pastikan full_name tidak kosong, jika kosong set default
	if user.FullName == "" {
		// Ambil nama dari email (bagian sebelum @) sebagai fallback
		emailParts := strings.Split(user.Email, "@")
		if len(emailParts) > 0 {
			user.FullName = emailParts[0]
		} else {
			user.FullName = "User"
		}
	}

	// Buat response user dengan data yang sudah di-ensure
	userResponse := fiber.Map{
		"id":            user.ID,
		"full_name":     user.FullName,
		"email":         user.Email,
		"phone":         user.Phone,
		"location":      user.Location,
		"bio":           user.Bio,
		"profile_image": user.ProfileImage, // Bisa null, itu normal
		"role":          user.Role,
		"created_at":    user.CreatedAt,
		"updated_at":    user.UpdatedAt,
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Login berhasil",
		"data": fiber.Map{
			"user":  userResponse,
			"token": token,
		},
	})
}

// GoogleAuthHandler dipertahankan sebagai alias kompatibilitas untuk klien lama.
// @Summary      Google authentication
// @Description  Login or register using Google ID token
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Param        request  body      GoogleAuthRequest  true  "Google Auth Request"
// @Success      200      {object}  map[string]interface{}
// @Failure      400      {object}  map[string]interface{}
// @Failure      401      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Router       /auth/google [post]
func GoogleAuthHandler(c *fiber.Ctx, db *gorm.DB) error {
	return googleAuthHandler(c, db, true)
}

// GoogleLoginHandler signs in an existing local user using a Google ID token.
func GoogleLoginHandler(c *fiber.Ctx, db *gorm.DB) error {
	return googleAuthHandler(c, db, false)
}

// GoogleRegisterHandler creates a local user using a Google ID token.
func GoogleRegisterHandler(c *fiber.Ctx, db *gorm.DB) error {
	return googleAuthHandler(c, db, true)
}

// googleAuthHandler only accepts the ID token. Email, name, Google ID, and
// profile image are always taken from Google's verified payload.
func googleAuthHandler(c *fiber.Ctx, db *gorm.DB, allowCreate bool) error {
	var req GoogleAuthRequest

	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Gagal parse request body",
			"error":   err.Error(),
		})
	}

	if strings.TrimSpace(req.IDToken) == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Field id_token wajib diisi",
		})
	}

	// Validate against the server-side OAuth Web Client ID. Never accept the
	// audience or identity fields from the mobile request.
	ctx := context.Background()
	audience := os.Getenv("GOOGLE_WEB_CLIENT_ID")
	if audience == "" {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "GOOGLE_WEB_CLIENT_ID belum dikonfigurasi",
		})
	}

	payload, err := idtoken.Validate(ctx, req.IDToken, audience)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Token Google tidak valid",
			"error":   err.Error(),
		})
	}

	// Extract identity only after signature, expiry, issuer, and audience have
	// been verified by Google's validator.
	if payload.Subject == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Token Google tidak memiliki subject",
		})
	}

	email, ok := payload.Claims["email"].(string)
	if !ok || email == "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Email tidak ditemukan di token",
		})
	}
	emailVerified, ok := payload.Claims["email_verified"].(bool)
	if !ok || !emailVerified {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Email Google belum terverifikasi",
		})
	}

	name, _ := payload.Claims["name"].(string)
	picture, _ := payload.Claims["picture"].(string)

	googleID := payload.Subject
	// Prefer the immutable Google subject. The verified email fallback links
	// legacy local accounts once, then persists the subject for future logins.
	var user models.User
	err = db.Where("google_id = ?", googleID).First(&user).Error
	if err == gorm.ErrRecordNotFound {
		err = db.Where("email = ?", email).First(&user).Error
	}

	if err == gorm.ErrRecordNotFound {
		if !allowCreate {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Akun Google belum terdaftar",
			})
		}

		// User belum ada, buat user baru
		var profileImage *string
		if picture != "" {
			profileImage = &picture
		}
		user = models.User{
			FullName:     name,
			Email:        email,
			GoogleID:     &googleID,
			Password:     nil, // Tidak ada password untuk Google Auth
			ProfileImage: profileImage,
			Role:         models.RoleUser,
		}

		if err := db.Create(&user).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"message": "Gagal membuat user",
				"error":   err.Error(),
			})
		}
	} else if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal mengambil data user",
			"error":   err.Error(),
		})
	} else {
		if user.GoogleID != nil && *user.GoogleID != googleID {
			return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
				"success": false,
				"message": "Token Google tidak cocok dengan akun",
			})
		}

		// Link a verified legacy email account to the immutable Google subject.
		user.GoogleID = &googleID
		// Update only token-derived profile data that is safe to refresh.
		if picture != "" {
			user.ProfileImage = &picture
		}
		if name != "" && user.FullName == "" {
			user.FullName = name
		}
		if err := db.Save(&user).Error; err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"message": "Gagal memperbarui user",
				"error":   err.Error(),
			})
		}
	}

	// Pastikan full_name tidak kosong, jika kosong set default
	if user.FullName == "" {
		// Ambil nama dari email (bagian sebelum @) sebagai fallback
		emailParts := strings.Split(user.Email, "@")
		if len(emailParts) > 0 {
			user.FullName = emailParts[0]
		} else {
			user.FullName = "User"
		}
	}

	// Generate JWT token
	token, err := utils.GenerateToken(user.ID, user.Email, string(user.Role))
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal generate token",
			"error":   err.Error(),
		})
	}

	// Buat response user dengan data yang sudah di-ensure
	userResponse := fiber.Map{
		"id":            user.ID,
		"full_name":     user.FullName,
		"email":         user.Email,
		"phone":         user.Phone,
		"location":      user.Location,
		"bio":           user.Bio,
		"profile_image": user.ProfileImage, // Bisa null, itu normal
		"role":          user.Role,
		"created_at":    user.CreatedAt,
		"updated_at":    user.UpdatedAt,
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "Login Google berhasil",
		"data": fiber.Map{
			"user":  userResponse,
			"token": token,
		},
	})
}

// GetProfileHandler mendapatkan profile user yang sedang login
// @Summary      Get user profile
// @Description  Get current authenticated user profile
// @Tags         Auth
// @Accept       json
// @Produce      json
// @Security     BearerAuth
// @Success      200      {object}  map[string]interface{}
// @Failure      401      {object}  map[string]interface{}
// @Failure      404      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Router       /profile [get]
func GetProfileHandler(c *fiber.Ctx, db *gorm.DB) error {
	userID, ok := c.Locals("user_id").(uint)
	if !ok {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "User ID tidak valid",
		})
	}

	var user models.User
	if err := db.Select("*").First(&user, userID).Error; err != nil {
		if err == gorm.ErrRecordNotFound {
			return c.Status(fiber.StatusNotFound).JSON(fiber.Map{
				"success": false,
				"message": "User tidak ditemukan",
			})
		}
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal mengambil data user",
			"error":   err.Error(),
		})
	}

	// Pastikan full_name tidak kosong, jika kosong set default
	if user.FullName == "" {
		// Ambil nama dari email (bagian sebelum @) sebagai fallback
		emailParts := strings.Split(user.Email, "@")
		if len(emailParts) > 0 {
			user.FullName = emailParts[0]
		} else {
			user.FullName = "User"
		}
	}

	// Buat response user dengan data yang sudah di-ensure
	userResponse := fiber.Map{
		"id":            user.ID,
		"full_name":     user.FullName,
		"email":         user.Email,
		"phone":         user.Phone,
		"location":      user.Location,
		"bio":           user.Bio,
		"profile_image": user.ProfileImage, // Bisa null, itu normal
		"role":          user.Role,
		"created_at":    user.CreatedAt,
		"updated_at":    user.UpdatedAt,
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    userResponse,
	})
}
