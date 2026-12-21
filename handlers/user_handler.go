package handlers

import (
	"backend_soundcave/models"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/gofiber/fiber/v2"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// CreateUserRequest struct untuk request create user
type CreateUserRequest struct {
	FullName     string  `json:"full_name" validate:"required"`
	Email        string  `json:"email" validate:"required,email"`
	Password     string  `json:"password" validate:"required,min=6"`
	Phone        *string `json:"phone"`
	Location     *string `json:"location"`
	Bio          *string `json:"bio"`
	ProfileImage *string `json:"profile_image"`
	Role         string  `json:"role"`
}

// UpdateUserRequest struct untuk request update user
type UpdateUserRequest struct {
	FullName     *string `json:"full_name"`
	Email        *string `json:"email" validate:"omitempty,email"`
	Password     *string `json:"password" validate:"omitempty,min=6"`
	Phone        *string `json:"phone"`
	Location     *string `json:"location"`
	Bio          *string `json:"bio"`
	ProfileImage *string `json:"profile_image"`
	Role         *string `json:"role"`
}

func validateUserAccount(name, email, password *string) string {
	if name != nil {
		length := utf8.RuneCountInString(strings.TrimSpace(*name))
		if length == 0 || length > 255 {
			return "Nama harus berisi 1 hingga 255 karakter"
		}
	}
	if email != nil {
		value := strings.TrimSpace(*email)
		address, err := mail.ParseAddress(value)
		if err != nil || address.Address != value || utf8.RuneCountInString(value) > 255 {
			return "Email tidak valid"
		}
	}
	if password != nil && (len(*password) < 6 || len(*password) > 72) {
		return "Password harus berisi 6 hingga 72 byte"
	}
	return ""
}

// CreateUserHandler membuat user baru
// @Summary      Create new user
// @Description  Create a new user account (admin only)
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        request  body      CreateUserRequest  true  "User Request"
// @Success      201      {object}  map[string]interface{}
// @Failure      400      {object}  map[string]interface{}
// @Failure      401      {object}  map[string]interface{}
// @Failure      403      {object}  map[string]interface{}
// @Failure      409      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /users [post]
func CreateUserHandler(c *fiber.Ctx, db *gorm.DB) error {
	var req CreateUserRequest

	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Gagal parse request body",
			"error":   err.Error(),
		})
	}

	req.FullName = strings.TrimSpace(req.FullName)
	req.Email = strings.TrimSpace(req.Email)
	if message := validateUserAccount(&req.FullName, &req.Email, &req.Password); message != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": message})
	}

	// Validasi email sudah ada
	var existingUser models.User
	if err := db.Unscoped().Where("email = ?", req.Email).First(&existingUser).Error; err == nil {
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

	// Set role default
	role := models.RoleUser
	if req.Role != "" {
		switch req.Role {
		case "admin":
			role = models.RoleAdmin
		case "premium":
			role = models.RolePremium
		case "user":
			role = models.RoleUser
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": "Role tidak valid. Pilih: user, admin, atau premium",
			})
		}
	}

	// Buat user baru
	hashedPasswordStr := string(hashedPassword)
	user := models.User{
		FullName:     req.FullName,
		Email:        req.Email,
		Password:     &hashedPasswordStr,
		Phone:        req.Phone,
		Location:     req.Location,
		Bio:          req.Bio,
		ProfileImage: req.ProfileImage,
		Role:         role,
	}

	if err := db.Create(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal membuat user",
			"error":   err.Error(),
		})
	}

	return c.Status(fiber.StatusCreated).JSON(fiber.Map{
		"success": true,
		"message": "User berhasil dibuat",
		"data":    user,
	})
}

// GetUsersHandler mendapatkan semua users dengan pagination
// @Summary      Get all users
// @Description  Get paginated list of users with filtering and search (admin only)
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        page    query     int     false  "Page number" default(1)
// @Param        limit   query     int     false  "Items per page" default(10)
// @Param        role    query     string  false  "Filter by role"
// @Param        search  query     string  false  "Search by name or email"
// @Success      200     {object}  map[string]interface{}
// @Failure      400     {object}  map[string]interface{}
// @Failure      401     {object}  map[string]interface{}
// @Failure      403     {object}  map[string]interface{}
// @Failure      500     {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /users [get]
func GetUsersHandler(c *fiber.Ctx, db *gorm.DB) error {
	users := make([]models.User, 0)

	// Pagination
	page := c.QueryInt("page", 1)
	limit := c.QueryInt("limit", 10)
	if page < 1 || limit < 1 {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Page dan limit harus lebih besar dari 0",
		})
	}

	// Query dengan pagination
	query := db.Model(&models.User{})

	// Filter by role jika ada
	if role := c.Query("role"); role != "" {
		query = query.Where("role = ?", role)
	}

	// Search by name atau email
	if search := c.Query("search"); search != "" {
		query = query.Where("full_name LIKE ? OR email LIKE ?", "%"+search+"%", "%"+search+"%")
	}

	// Get total count
	var total int64
	err := query.Count(&total).Error
	if err == nil && int64(page-1) <= total/int64(limit) {
		offset := (page - 1) * limit
		err = query.Offset(offset).Limit(limit).Order("created_at DESC, id DESC").Find(&users).Error
	}
	if err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal mengambil data users",
			"error":   err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    users,
		"pagination": fiber.Map{
			"page":  page,
			"limit": limit,
			"total": total,
			"pages": total/int64(limit) + min(total%int64(limit), 1),
		},
	})
}

// GetUserHandler mendapatkan user by ID
// @Summary      Get user by ID
// @Description  Get user details by ID as an admin or the account owner
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        id   path      int  true  "User ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  map[string]interface{}
// @Failure      401  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]interface{}
// @Failure      500  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /users/{id} [get]
func GetUserHandler(c *fiber.Ctx, db *gorm.DB) error {
	id, _ := c.ParamsInt("id")

	var user models.User
	if err := db.First(&user, "id = ?", id).Error; err != nil {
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

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"data":    user,
	})
}

// UpdateUserHandler mengupdate user
// @Summary      Update user
// @Description  Update user information as an admin or the account owner. Only admins can change roles.
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        id       path      int                true  "User ID"
// @Param        request  body      UpdateUserRequest  true  "Update User Request"
// @Success      200      {object}  map[string]interface{}
// @Failure      400      {object}  map[string]interface{}
// @Failure      401      {object}  map[string]interface{}
// @Failure      403      {object}  map[string]interface{}
// @Failure      404      {object}  map[string]interface{}
// @Failure      409      {object}  map[string]interface{}
// @Failure      500      {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /users/{id} [put]
func UpdateUserHandler(c *fiber.Ctx, db *gorm.DB) error {
	id, _ := c.ParamsInt("id")

	var user models.User
	if err := db.First(&user, "id = ?", id).Error; err != nil {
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

	var req UpdateUserRequest
	if err := c.BodyParser(&req); err != nil {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
			"success": false,
			"message": "Gagal parse request body",
			"error":   err.Error(),
		})
	}

	updates := make(map[string]interface{})
	if req.Role != nil && *req.Role != string(user.Role) {
		if c.Locals("user_id") == user.ID &&
			(user.Role != models.RoleAdmin || c.Locals("role") != string(models.RoleAdmin)) {
			return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
				"success": false,
				"message": "Hanya admin yang dapat mengubah role",
			})
		}
		switch *req.Role {
		case "admin", "premium", "user":
			updates["role"] = *req.Role
		default:
			return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
				"success": false,
				"message": "Role tidak valid. Pilih: user, admin, atau premium",
			})
		}
	}

	if message := validateUserAccount(req.FullName, req.Email, req.Password); message != "" {
		return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{"success": false, "message": message})
	}

	if req.FullName != nil {
		updates["full_name"] = strings.TrimSpace(*req.FullName)
	}

	if req.Email != nil {
		// Cek email sudah digunakan oleh user lain
		var existingUser models.User
		email := strings.TrimSpace(*req.Email)
		if err := db.Unscoped().Where("email = ? AND id != ?", email, id).First(&existingUser).Error; err == nil {
			return c.Status(fiber.StatusConflict).JSON(fiber.Map{
				"success": false,
				"message": "Email sudah digunakan",
			})
		}
		updates["email"] = email
	}

	if req.Password != nil {
		hashedPassword, err := bcrypt.GenerateFromPassword([]byte(*req.Password), bcrypt.DefaultCost)
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"message": "Gagal hash password",
				"error":   err.Error(),
			})
		}
		updates["password"] = string(hashedPassword)
	}

	if req.Phone != nil {
		updates["phone"] = *req.Phone
	}

	if req.Location != nil {
		updates["location"] = *req.Location
	}

	if req.Bio != nil {
		updates["bio"] = *req.Bio
	}

	if req.ProfileImage != nil {
		updates["profile_image"] = *req.ProfileImage
	}

	if err := db.Model(&user).Updates(updates).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal mengupdate user",
			"error":   err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "User berhasil diupdate",
		"data":    user,
	})
}

// DeleteUserHandler menghapus user (soft delete)
// @Summary      Delete user
// @Description  Soft delete a user by ID (admin only)
// @Tags         Users
// @Accept       json
// @Produce      json
// @Param        id   path      int  true  "User ID"
// @Success      200  {object}  map[string]interface{}
// @Failure      400  {object}  map[string]interface{}
// @Failure      401  {object}  map[string]interface{}
// @Failure      403  {object}  map[string]interface{}
// @Failure      404  {object}  map[string]interface{}
// @Failure      500  {object}  map[string]interface{}
// @Security     BearerAuth
// @Router       /users/{id} [delete]
func DeleteUserHandler(c *fiber.Ctx, db *gorm.DB) error {
	id, _ := c.ParamsInt("id")

	var user models.User
	if err := db.First(&user, "id = ?", id).Error; err != nil {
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

	if err := db.Delete(&user).Error; err != nil {
		return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
			"success": false,
			"message": "Gagal menghapus user",
			"error":   err.Error(),
		})
	}

	return c.Status(fiber.StatusOK).JSON(fiber.Map{
		"success": true,
		"message": "User berhasil dihapus",
	})
}
