package homepage

import (
	"context"
	"encoding/json"
	"net/url"
	"regexp"
	"strings"
	"unicode"
)

type section struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Version  int             `json:"version"`
	Enabled  *bool           `json:"enabled"`
	Settings json.RawMessage `json:"settings"`
}

type heroSettings struct {
	Slides []heroSlide `json:"slides"`
}

type heroSlide struct {
	Href           string     `json:"href,omitempty"`
	ID             string     `json:"id"`
	DesktopImageID int64      `json:"desktop_image_id"`
	MobileImageID  *int64     `json:"mobile_image_id,omitempty"`
	Alt            string     `json:"alt"`
	Enabled        *bool      `json:"enabled"`
	Link           *slideLink `json:"link,omitempty"`
}

type slideLink struct {
	Type     string `json:"type"`
	TargetID int64  `json:"target_id,omitempty"`
	URL      string `json:"url,omitempty"`
}

type invalidLayout struct {
	Code      string `json:"error"`
	SectionID string `json:"section_id,omitempty"`
	SlideID   string `json:"slide_id,omitempty"`
}

func (err invalidLayout) Error() string { return err.Code }

type sectionValidator func(context.Context, queryer, section, bool) (json.RawMessage, error)

var backgroundHex = regexp.MustCompile(`^#[0-9A-Fa-f]{6}$`)

var validators = map[string]map[int]sectionValidator{
	"hero_slider":       {1: validateHero},
	"storefront_layout": {1: validateStorefrontLayout},
}

func validateStorefrontLayout(_ context.Context, _ queryer, current section, publishing bool) (json.RawMessage, error) {
	var settings struct {
		Blocks []struct {
			ID                 string   `json:"id"`
			Type               string   `json:"type"`
			Columns            int      `json:"columns"`
			ProductCount       *int     `json:"productCount"`
			Tone               string   `json:"bgTone"`
			BackgroundColor    string   `json:"backgroundColor"`
			Visible            *bool    `json:"visible"`
			Title              string   `json:"title"`
			Subtitle           string   `json:"subtitle"`
			CTA                string   `json:"ctaText"`
			Image              string   `json:"image"`
			SelectedCategories []string `json:"selectedCategoryIds"`
			TargetCategory     string   `json:"targetCategoryId"`
			BannersPerRow      *int     `json:"bannersPerRow"`
			Banners            []struct {
				ID    string `json:"id"`
				Image string `json:"image"`
				Alt   string `json:"alt"`
				Link  string `json:"link"`
			} `json:"banners"`
		} `json:"blocks"`
	}
	if json.Unmarshal(current.Settings, &settings) != nil || settings.Blocks == nil {
		return nil, invalidLayout{Code: "invalid_section_settings", SectionID: current.ID}
	}
	seen := map[string]bool{}
	for _, block := range settings.Blocks {
		switch block.Type {
		case "hero", "categories", "category_showcase", "flash_sale", "products_new", "banner_grid", "features", "testimonials", "newsletter":
		default:
			return nil, invalidLayout{Code: "unsupported_section", SectionID: block.ID}
		}
		if strings.TrimSpace(block.ID) == "" || seen[block.ID] || block.Columns < 2 || block.Columns > 4 || block.Visible == nil {
			return nil, invalidLayout{Code: "invalid_section_settings", SectionID: block.ID}
		}
		if block.ProductCount != nil && (*block.ProductCount < 1 || *block.ProductCount > 100) {
			return nil, invalidLayout{Code: "invalid_product_count", SectionID: block.ID}
		}
		if block.BackgroundColor != "" && !backgroundHex.MatchString(block.BackgroundColor) {
			return nil, invalidLayout{Code: "invalid_background_color", SectionID: block.ID}
		}
		if block.Type == "banner_grid" {
			if block.BannersPerRow != nil && (*block.BannersPerRow < 1 || *block.BannersPerRow > 4) {
				return nil, invalidLayout{Code: "invalid_section_settings", SectionID: block.ID}
			}
			seenBanners := map[string]bool{}
			for _, banner := range block.Banners {
				if strings.TrimSpace(banner.ID) == "" || seenBanners[banner.ID] {
					return nil, invalidLayout{Code: "invalid_section_settings", SectionID: block.ID}
				}
				seenBanners[banner.ID] = true
				if (banner.Image == "" && publishing && *block.Visible) ||
					(banner.Image != "" && !validLink(slideLink{Type: "url", URL: banner.Image})) {
					return nil, invalidLayout{Code: "invalid_banner_image", SectionID: block.ID, SlideID: banner.ID}
				}
				if banner.Link != "" && !validLink(slideLink{Type: "url", URL: banner.Link}) {
					return nil, invalidLayout{Code: "invalid_banner_link", SectionID: block.ID, SlideID: banner.ID}
				}
			}
		}
		switch block.Tone {
		case "white", "soft", "navy", "indigo":
		default:
			return nil, invalidLayout{Code: "invalid_section_settings", SectionID: block.ID}
		}
		seen[block.ID] = true
	}
	return current.Settings, nil
}

func validateLayout(ctx context.Context, db queryer, raw []byte, publishing bool) ([]section, error) {
	var sections []section
	if json.Unmarshal(raw, &sections) != nil || sections == nil {
		return nil, invalidLayout{Code: "invalid_sections"}
	}
	result := make([]section, 0, len(sections))
	seen := map[string]bool{}
	for _, current := range sections {
		if strings.TrimSpace(current.ID) == "" || len(current.ID) > 120 || seen[current.ID] ||
			strings.TrimSpace(current.Type) == "" || current.Version < 1 || current.Enabled == nil {
			return nil, invalidLayout{Code: "invalid_section", SectionID: current.ID}
		}
		seen[current.ID] = true
		var settings map[string]json.RawMessage
		if json.Unmarshal(current.Settings, &settings) != nil || settings == nil {
			return nil, invalidLayout{Code: "invalid_section_settings", SectionID: current.ID}
		}
		if publishing && !*current.Enabled {
			continue
		}
		validate := validators[current.Type][current.Version]
		if validate == nil {
			if publishing {
				return nil, invalidLayout{Code: "unsupported_section", SectionID: current.ID}
			}
		} else {
			next, err := validate(ctx, db, current, publishing)
			if err != nil {
				return nil, err
			}
			current.Settings = next
		}
		result = append(result, current)
	}
	return result, nil
}

func validateHero(ctx context.Context, db queryer, current section, publishing bool) (json.RawMessage, error) {
	var settings heroSettings
	if json.Unmarshal(current.Settings, &settings) != nil || settings.Slides == nil {
		return nil, invalidLayout{Code: "invalid_hero_slides", SectionID: current.ID}
	}
	seen := map[string]bool{}
	publicSlides := make([]heroSlide, 0, len(settings.Slides))
	for _, slide := range settings.Slides {
		problem := func(code string) error { return invalidLayout{Code: code, SectionID: current.ID, SlideID: slide.ID} }
		if strings.TrimSpace(slide.ID) == "" || len(slide.ID) > 120 || seen[slide.ID] || slide.Enabled == nil {
			return nil, problem("invalid_slide")
		}
		seen[slide.ID] = true
		if publishing && !*slide.Enabled {
			continue
		}
		if slide.DesktopImageID < 0 || (publishing && slide.DesktopImageID == 0) || (slide.MobileImageID != nil && *slide.MobileImageID < 1) {
			return nil, problem("invalid_slide_image")
		}
		if slide.Link != nil && !validLink(*slide.Link) && (publishing || !incompleteLink(*slide.Link)) {
			return nil, problem("invalid_slide_link")
		}
		if publishing {
			slide.Href = ""
			var exists bool
			err := db.QueryRowContext(ctx, `SELECT
				EXISTS (SELECT 1 FROM homepage_media WHERE id=$1)
				AND ($2::bigint IS NULL OR EXISTS (SELECT 1 FROM homepage_media WHERE id=$2))`,
				slide.DesktopImageID, slide.MobileImageID).Scan(&exists)
			if err != nil {
				return nil, err
			}
			if !exists {
				return nil, problem("invalid_slide_image")
			}
			publicSlides = append(publicSlides, slide)
		}
	}
	if !publishing {
		return current.Settings, nil
	}
	return json.Marshal(heroSettings{Slides: publicSlides})
}

func incompleteLink(link slideLink) bool {
	return link.TargetID == 0 && link.URL == "" &&
		(link.Type == "url" || link.Type == "product" || link.Type == "category")
}

func validLink(link slideLink) bool {
	switch link.Type {
	case "product", "category":
		return link.TargetID > 0 && link.URL == ""
	case "url":
		if link.TargetID != 0 || link.URL == "" || strings.ContainsRune(link.URL, '\\') || strings.IndexFunc(link.URL, unicode.IsSpace) >= 0 {
			return false
		}
		parsed, err := url.Parse(link.URL)
		if err != nil || parsed.User != nil {
			return false
		}
		if parsed.Host == "" {
			return parsed.Scheme == "" && strings.HasPrefix(link.URL, "/") && !strings.HasPrefix(link.URL, "//")
		}
		return parsed.Scheme == "https" || parsed.Scheme == "http"
	default:
		return false
	}
}
