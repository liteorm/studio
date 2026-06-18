package main

import "time"

// A small developer-community / blog schema: users write posts in categories,
// tag them, comment on each other's posts, and each has a profile. It exercises
// belongs-to, has-many, many-to-many, and has-one relations across strings,
// text, booleans, ints, floats, and timestamps — so the studio's grid, filters,
// full-table search, foreign-key navigation, schema visualizer, and AI features
// all have something real to work with.

type User struct {
	ID        int64     `orm:"id,pk"`
	Name      string    `orm:"name,notnull"`
	Email     string    `orm:"email,unique,notnull"`
	Role      string    `orm:"role,default:member"` // member | editor | admin
	Active    bool      `orm:"active,default:true"`
	Bio       string    `orm:"bio,type:text"`
	CreatedAt time.Time `orm:"created_at"`

	Posts    []Post    `orm:"fk:author_id"` // has-many
	Comments []Comment `orm:"fk:author_id"` // has-many
	Profile  *Profile  `orm:"fk:user_id"`   // has-one
}

func (User) TableName() string { return "users" }

type Profile struct {
	ID      int64  `orm:"id,pk"`
	UserID  int64  `orm:"user_id,unique,notnull"`
	Avatar  string `orm:"avatar_url"`
	Website string `orm:"website"`
	Company string `orm:"company"`
	Karma   int    `orm:"karma,default:0"`

	User User `orm:"fk:user_id"` // belongs-to → users
}

func (Profile) TableName() string { return "profiles" }

type Category struct {
	ID          int64  `orm:"id,pk"`
	Name        string `orm:"name,unique,notnull"`
	Slug        string `orm:"slug,unique,notnull"`
	Description string `orm:"description,type:text"`

	Posts []Post `orm:"fk:category_id"` // has-many
}

func (Category) TableName() string { return "categories" }

type Post struct {
	ID         int64     `orm:"id,pk"`
	Title      string    `orm:"title,notnull"`
	Slug       string    `orm:"slug,unique,notnull"`
	Body       string    `orm:"body,type:text"`
	Excerpt    string    `orm:"excerpt"`
	Published  bool      `orm:"published,default:false"`
	ViewCount  int       `orm:"view_count,default:0"`
	Rating     float64   `orm:"rating,default:0"`
	AuthorID   int64     `orm:"author_id,notnull"`
	CategoryID int64     `orm:"category_id,notnull"`
	CreatedAt  time.Time `orm:"created_at"`
	UpdatedAt  time.Time `orm:"updated_at"`

	Author   User      `orm:"fk:author_id"`   // belongs-to → users
	Category Category  `orm:"fk:category_id"` // belongs-to → categories
	Comments []Comment `orm:"fk:post_id"`     // has-many
	Tags     []Tag     `orm:"m2m:post_tags"`  // many-to-many
}

func (Post) TableName() string { return "posts" }

type Comment struct {
	ID        int64     `orm:"id,pk"`
	Body      string    `orm:"body,type:text,notnull"`
	PostID    int64     `orm:"post_id,notnull"`
	AuthorID  int64     `orm:"author_id,notnull"`
	Approved  bool      `orm:"approved,default:false"`
	CreatedAt time.Time `orm:"created_at"`

	Post   Post `orm:"fk:post_id"`   // belongs-to → posts
	Author User `orm:"fk:author_id"` // belongs-to → users
}

func (Comment) TableName() string { return "comments" }

type Tag struct {
	ID    int64  `orm:"id,pk"`
	Name  string `orm:"name,unique,notnull"`
	Color string `orm:"color,default:#6c8cff"`

	Posts []Post `orm:"m2m:post_tags"` // many-to-many
}

func (Tag) TableName() string { return "tags" }
