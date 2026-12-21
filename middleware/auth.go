package middleware

import (
	"backend_soundcave/models"
	"backend_soundcave/utils"
	"errors"
	"log"
	"strings"

	"github.com/gofiber/fiber/v2"
	"gorm.io/gorm"
)

// AuthMiddleware middleware untuk memverifikasi JWT token
func AuthMiddleware(c *fiber.Ctx) error {
	authHeader := c.Get("Authorization")
	// Debug logging for Swagger 401 issue
	if strings.HasPrefix(c.Path(), "/api/swagger") || strings.Contains(c.Path(), "/docs/") {
		// skip logging for swagger static files
	} else if authHeader != "" {
		// Only log the first few characters of the token for security
		tokenPreview := ""
		if len(authHeader) > 20 {
			tokenPreview = authHeader[:20] + "..."
		} else {
			tokenPreview = authHeader
		}
		log.Printf("[DEBUG] AuthMiddleware: Received Authorization header: %s", tokenPreview)
	} else {
		log.Printf("[DEBUG] AuthMiddleware: No Authorization header received for path: %s", c.Path())
	}

	if authHeader == "" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Token tidak ditemukan",
		})
	}

	// Extract token dari "Bearer <token>"
	parts := strings.Split(authHeader, " ")
	if len(parts) != 2 || parts[0] != "Bearer" {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Format token tidak valid",
		})
	}

	token := parts[1]

	// Validate token
	claims, err := utils.ValidateToken(token)
	if err != nil {
		return c.Status(fiber.StatusUnauthorized).JSON(fiber.Map{
			"success": false,
			"message": "Token tidak valid atau sudah expired",
			"error":   err.Error(),
		})
	}

	// Simpan claims ke context
	c.Locals("user_id", uint(claims.UserID))
	c.Locals("email", claims.Email)
	c.Locals("role", claims.Role)

	return c.Next()
}

// AdminMiddleware middleware untuk memverifikasi admin role
func AdminMiddleware(c *fiber.Ctx) error {
	if c.Locals("role") != string(models.RoleAdmin) {
		return adminAccessDenied(c)
	}

	return c.Next()
}

// UserManagementAccess checks the current account role for user administration.
// Profile routes can also allow access to the caller's own user record.
func UserManagementAccess(db *gorm.DB, allowSelf bool) fiber.Handler {
	return func(c *fiber.Ctx) error {
		actorID, _ := c.Locals("user_id").(uint)
		if c.Params("id") != "" {
			targetID, err := c.ParamsInt("id")
			if err != nil || targetID <= 0 {
				return c.Status(fiber.StatusBadRequest).JSON(fiber.Map{
					"success": false,
					"message": "User ID tidak valid",
				})
			}
			if allowSelf && uint(targetID) == actorID {
				return c.Next()
			}
		}

		if c.Locals("role") != string(models.RoleAdmin) {
			return adminAccessDenied(c)
		}

		var admin models.User
		err := db.Select("id").Where("id = ? AND role = ?", actorID, models.RoleAdmin).Take(&admin).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return adminAccessDenied(c)
		}
		if err != nil {
			return c.Status(fiber.StatusInternalServerError).JSON(fiber.Map{
				"success": false,
				"message": "Gagal memverifikasi akses admin",
			})
		}

		return c.Next()
	}
}

func adminAccessDenied(c *fiber.Ctx) error {
	return c.Status(fiber.StatusForbidden).JSON(fiber.Map{
		"success": false,
		"message": "Akses ditolak. Hanya admin yang dapat mengakses",
	})
}
