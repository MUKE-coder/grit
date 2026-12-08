package scaffold

import "strings"

// The public pages of a Next.js web app: the home page and the blog. They are
// server components (H22 in the contact-app review). They used to be client
// components that fetched their posts with React Query after hydration, so the
// HTML a crawler or a first paint received held loading skeletons and no posts,
// and every page shared the site's one title.

// webBlogAPILib emits apps/web/lib/blog-api.ts: the server-side reads the pages
// make.
func webBlogAPILib() string {
	return `import { cache } from "react";
import type { Blog, PaginatedResponse } from "@repo/shared/types";
import { API_VERSION } from "@/lib/api";

// Server-side reads of the public blog API, for server components.
//
// In Docker the web container reaches the API by its service name, which the
// production compose file passes as API_INTERNAL_URL. Everywhere else the
// public URL works from the server as well.
//
// API_URL is in the chain because that is the name the generated root .env
// sets, and leaving it out is how the rest of the app came to disagree with
// this file about where the API is: everything else fell back to API_URL and
// this one fell back to 8080.
const API_URL = (
  process.env.API_INTERNAL_URL ||
  process.env.NEXT_PUBLIC_API_URL ||
  process.env.API_URL ||
  "http://localhost:8080"
).replace(/\/+$/, "");

// The pages revalidate on the same interval, so a published edit shows within
// a minute.
const REVALIDATE_SECONDS = 60;

type BlogPage = {
  blogs: Blog[];
  meta: PaginatedResponse<Blog>["meta"] | undefined;
};

async function apiGet<T>(path: string): Promise<{ status: number; body: T | null }> {
  try {
    const res = await fetch(` + "`" + `${API_URL}/api/${API_VERSION}${path}` + "`" + `, {
      next: { revalidate: REVALIDATE_SECONDS },
    });
    if (!res.ok) return { status: res.status, body: null };
    return { status: res.status, body: (await res.json()) as T };
  } catch {
    // The API is unreachable, as it is while next build runs in CI. A list
    // renders without posts and fills in at the next revalidation.
    return { status: 0, body: null };
  }
}

// Published posts, newest first. cache() shares one request between the page
// and its metadata.
export const getPublishedBlogs = cache(
  async (page: number, pageSize: number): Promise<BlogPage> => {
    const { body } = await apiGet<PaginatedResponse<Blog>>(
      ` + "`" + `/blogs?page=${page}&page_size=${pageSize}` + "`" + `
    );
    return { blogs: body?.data ?? [], meta: body?.meta };
  }
);

// One published post, or null when there is none by that slug. An API that
// fails is an error, not a missing post, so it is not cached as a 404.
export const getPublishedBlog = cache(async (slug: string): Promise<Blog | null> => {
  const { status, body } = await apiGet<{ data: Blog }>(` + "`" + `/blogs/${encodeURIComponent(slug)}` + "`" + `);
  if (status === 404) return null;
  if (!body) throw new Error(` + "`" + `the blog API answered ${status || "nothing"} for ${slug}` + "`" + `);
  return body.data;
});
`
}

// webLandingPage emits apps/web/app/(marketing)/page.tsx.
//
// The grit:home:blog-* markers are what grit remove resource Blog cuts out, and
// what this writer cuts when the project has no Blog model. See blog_regions.go
// for why that happens here rather than only there.
func webLandingPage(opts Options, hasBlog bool) string {
	src := `import { ArrowRight, Database, LayoutDashboard, Zap } from "lucide-react";
import Link from "next/link";
import { HeroPreview } from "@/components/marketing/hero-preview";
` + landingSignupImport(opts) + `// grit:home:blog-import
import { getPublishedBlogs } from "@/lib/blog-api";
import { DevLinks } from "@/components/dev-links";

// Where the admin panel is. A triple project runs it on its own port; a double
// has it as a route group in this app. NEXT_PUBLIC_ADMIN_URL overrides both.
const ADMIN_URL = process.env.NEXT_PUBLIC_ADMIN_URL || "{{ADMIN_HREF}}";

// Rendered on the server and refreshed every minute, so the first paint, and
// what a crawler reads, already holds the latest posts.
export const revalidate = 60;

export default async function HomePage() {
  // grit:home:blog-hook-start
  const { blogs } = await getPublishedBlogs(1, 3);
  // grit:home:blog-hook-end

  return (
    <div className="flex flex-col">
      {/* Hero.
          The headline block is held to max-w-2xl so the measure stays
          readable, and the product sits below it at the page's full width.
          py-20 rather than py-24 because there is something under the
          buttons now: the old spacing was holding up an empty screen. */}
      {/* overflow-x-clip, not hidden: the preview's glow is deliberately
          wider than its frame, and at 375px that bled 24px past the viewport
          and gave the whole page a horizontal scrollbar. clip contains it
          without making this section a scroll container. */}
      <section className="overflow-x-clip">
        <div className="mx-auto max-w-5xl px-6 pb-20 pt-20 sm:pt-24">
          <div className="mx-auto max-w-2xl text-center">
            <h1 className="text-5xl font-bold tracking-tight sm:text-6xl">
              ` + landingHeadline(opts) + `
            </h1>

            <p className="mt-6 text-lg text-text-secondary leading-relaxed max-w-lg mx-auto">
              ` + landingSubhead(opts) + `
            </p>

            <div className="mt-10 flex flex-col sm:flex-row items-center justify-center gap-4">
` + landingHeroCTAs(opts) + `            </div>
          </div>

          {/* The product itself. Its own components, its own tokens, and
              nothing in it that the dashboard does not really show. */}
          <div className="mt-16 sm:mt-20">
            <HeroPreview />
          </div>
        </div>
      </section>

` + landingFeatureSection(opts) + `
      {/* grit:home:blog-start */}
      {/* Recent Posts */}
      <section className="border-t border-border/50 bg-bg-secondary/30">
        <div className="mx-auto max-w-5xl px-6 py-20">
          <div className="flex items-center justify-between mb-10">
            <div>
              <h2 className="text-2xl font-bold tracking-tight">Recent Posts</h2>
              <p className="mt-1 text-sm text-text-secondary">Latest articles and updates</p>
            </div>
            <Link
              href="/blog"
              className="-mr-2 flex items-center gap-1 rounded-lg px-2 py-1.5 text-sm font-medium text-accent transition-colors hover:text-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
            >
              View all <ArrowRight className="h-3.5 w-3.5" />
            </Link>
          </div>

          {blogs.length > 0 ? (
            <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
              {blogs.map((blog) => (
                <Link
                  key={blog.id}
                  href={` + blogHref(opts) + `}
                  className="group rounded-xl border border-border bg-bg-elevated overflow-hidden hover:border-accent/40 hover:shadow-lg hover:shadow-accent/5 transition-[color,background-color,border-color,box-shadow,opacity,transform] duration-300"
                >
                  <div className="h-48 bg-bg-hover overflow-hidden">
                    {blog.image ? (
                      <img
                        src={blog.image}
                        alt={blog.title}
                        width={640}
                        height={384}
                        loading="lazy"
                        decoding="async"
                        className="h-full w-full object-cover group-hover:scale-105 transition-transform duration-500"
                      />
                    ) : (
                      <div className="h-full w-full flex items-center justify-center bg-gradient-to-br from-accent/10 to-accent/5">
                        <span className="text-4xl font-bold text-accent/20">{blog.title.charAt(0)}</span>
                      </div>
                    )}
                  </div>
                  <div className="p-5">
                    <p className="text-xs text-text-muted mb-2">
                      {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
                        month: "short",
                        day: "numeric",
                        year: "numeric",
                      })}
                    </p>
                    <h3 className="font-semibold text-foreground group-hover:text-accent transition-colors line-clamp-2">
                      {blog.title}
                    </h3>
                    {blog.excerpt && (
                      <p className="mt-2 text-sm text-text-secondary line-clamp-2">{blog.excerpt}</p>
                    )}
                  </div>
                </Link>
              ))}
            </div>
          ) : (
            <div className="text-center py-12">
              <p className="text-text-muted text-sm">No blog posts yet. Create your first post in the admin panel.</p>
            </div>
          )}
        </div>
      </section>
      {/* grit:home:blog-end */}

      {/* v3.31.49 -- DevLinks renders in development only. Surfaces
          every URL the ` + "`" + `grit new` + "`" + ` welcome banner prints (API, GORM
          Studio, Sentinel, Pulse, Admin, MinIO, Mailhog, ...) so
          the operator doesn't have to keep the terminal around. */}
      <DevLinks />
    </div>
  );
}
`
	if !hasBlog {
		return withoutBlogOnTheLandingPage(src)
	}
	return src
}

// webBlogListPage emits apps/web/app/(marketing)/blog/page.tsx.
// blogHref is the JSX expression that links to one post.
//
// A path segment where a server (or a SPA router) can resolve it. A query
// parameter in a static export, which has to have a file for every URL it
// serves and cannot have one per post.
func blogHref(opts Options) string {
	if opts.StaticExport() {
		return "`/blog/view?slug=${encodeURIComponent(blog.slug)}`"
	}
	return "`/blog/${blog.slug}`"
}

func webBlogListPage(opts Options) string {
	// One set of markup, two ways of getting the data into it.
	if opts.StaticExport() {
		// No server to render on, so the page number is read from the URL in the
		// browser and the posts are fetched there. Same markup, same API.
		return `"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { getPublishedBlogs } from "@/lib/blog-api";

const PAGE_SIZE = 9;

// useSearchParams cannot be read while prerendering: the page number is not
// known until a browser has a URL. Suspense gives React something to render
// until then, and without it the export fails the whole build.
export default function BlogListPage() {
  return (
    <Suspense fallback={<div className="mx-auto max-w-5xl px-6 py-16 text-text-muted">Loading...</div>}>
      <BlogList />
    </Suspense>
  );
}

function BlogList() {
  const requested = Number(useSearchParams().get("page"));
  const page = Number.isInteger(requested) && requested > 0 ? requested : 1;
  const [blogs, setBlogs] = useState<Awaited<ReturnType<typeof getPublishedBlogs>>["blogs"]>([]);
  const [pages, setPages] = useState(0);

  useEffect(() => {
    let live = true;
    getPublishedBlogs(page, PAGE_SIZE).then(({ blogs: b, meta }) => {
      if (!live) return;
      setBlogs(b);
      setPages(meta?.pages ?? 0);
    });
    return () => {
      live = false;
    };
  }, [page]);

  const pageHref = (n: number) => (n <= 1 ? "/blog" : ` + "`" + `/blog?page=${n}` + "`" + `);
  return (
    <div className="mx-auto max-w-5xl px-6 py-16">
      {/* Header */}
      <div className="mb-12">
        <h1 className="text-4xl font-bold tracking-tight">Blog</h1>
        <p className="mt-2 text-text-secondary">
          Insights, tutorials, and updates from the team.
        </p>
      </div>

      {blogs.length > 0 ? (
        <>
          <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
            {blogs.map((blog) => (
              <Link
                key={blog.id}
                href={` + blogHref(opts) + `}
                className="group rounded-xl border border-border bg-bg-elevated overflow-hidden hover:border-accent/40 hover:shadow-lg hover:shadow-accent/5 transition-[color,background-color,border-color,box-shadow,opacity,transform] duration-300"
              >
                <div className="h-52 bg-bg-hover overflow-hidden">
                  {blog.image ? (
                    <img
                      src={blog.image}
                      alt={blog.title}
                      width={640}
                      height={416}
                      loading="lazy"
                      decoding="async"
                      className="h-full w-full object-cover group-hover:scale-105 transition-transform duration-500"
                    />
                  ) : (
                    <div className="h-full w-full flex items-center justify-center bg-gradient-to-br from-accent/10 to-accent/5">
                      <span className="text-5xl font-bold text-accent/20">
                        {blog.title.charAt(0)}
                      </span>
                    </div>
                  )}
                </div>
                <div className="p-5">
                  <p className="text-xs text-text-muted mb-2.5">
                    {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
                      month: "short",
                      day: "numeric",
                      year: "numeric",
                    })}
                  </p>
                  <h2 className="font-semibold text-foreground group-hover:text-accent transition-colors line-clamp-2 text-lg leading-snug">
                    {blog.title}
                  </h2>
                  {blog.excerpt && (
                    <p className="mt-2.5 text-sm text-text-secondary line-clamp-3 leading-relaxed">
                      {blog.excerpt}
                    </p>
                  )}
                  <span className="mt-4 inline-block text-xs font-medium text-accent group-hover:text-accent-hover transition-colors">
                    Read more &rarr;
                  </span>
                </div>
              </Link>
            ))}
          </div>

          {/* Pagination */}
          {pages > 1 && (
            <nav aria-label="Blog pages" className="mt-12 flex items-center justify-center gap-2">
              {page > 1 ? (
                <Link
                  href={pageHref(page - 1)}
                  className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary hover:bg-bg-hover hover:text-foreground transition-colors"
                >
                  <ChevronLeft className="h-4 w-4" />
                  Previous
                </Link>
              ) : (
                <span aria-disabled="true" className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary opacity-40">
                  <ChevronLeft className="h-4 w-4" />
                  Previous
                </span>
              )}
              <div className="flex items-center gap-1 px-3">
                {Array.from({ length: pages }).map((_, i) => (
                  <Link
                    key={i + 1}
                    href={pageHref(i + 1)}
                    aria-current={page === i + 1 ? "page" : undefined}
                    className={` + "`" + `flex h-8 w-8 items-center justify-center rounded-lg text-sm font-medium transition-colors ${
                      page === i + 1
                        ? "bg-accent text-accent-fg"
                        : "text-text-secondary hover:bg-bg-hover hover:text-foreground"
                    }` + "`" + `}
                  >
                    {i + 1}
                  </Link>
                ))}
              </div>
              {page < pages ? (
                <Link
                  href={pageHref(page + 1)}
                  className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary hover:bg-bg-hover hover:text-foreground transition-colors"
                >
                  Next
                  <ChevronRight className="h-4 w-4" />
                </Link>
              ) : (
                <span aria-disabled="true" className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary opacity-40">
                  Next
                  <ChevronRight className="h-4 w-4" />
                </span>
              )}
            </nav>
          )}
        </>
      ) : (
        <div className="text-center py-20">
          <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-2xl bg-bg-elevated border border-border">
            <span className="text-2xl text-text-muted">&#9998;</span>
          </div>
          <h3 className="text-lg font-semibold text-foreground">No posts yet</h3>
          <p className="mt-1 text-sm text-text-muted">
            Blog posts will appear here once published from the admin panel.
          </p>
        </div>
      )}
    </div>
  );
}
`
	}

	// A server component: it awaits searchParams and fetches during the render,
	// so each page is HTML a crawler can read and a reader can share.
	return `import type { Metadata } from "next";
import Link from "next/link";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { getPublishedBlogs } from "@/lib/blog-api";

export const metadata: Metadata = {
  title: "Blog",
  description: "Insights, tutorials, and updates from the team.",
};

const PAGE_SIZE = 9;

export default async function BlogListPage({
  searchParams,
}: {
  searchParams: Promise<{ page?: string }>;
}) {
  const requested = Number((await searchParams).page);
  const page = Number.isInteger(requested) && requested > 0 ? requested : 1;
  const { blogs, meta } = await getPublishedBlogs(page, PAGE_SIZE);
  const pages = meta?.pages ?? 0;
  const pageHref = (n: number) => (n <= 1 ? "/blog" : ` + "`" + `/blog?page=${n}` + "`" + `);
  return (
    <div className="mx-auto max-w-5xl px-6 py-16">
      {/* Header */}
      <div className="mb-12">
        <h1 className="text-4xl font-bold tracking-tight">Blog</h1>
        <p className="mt-2 text-text-secondary">
          Insights, tutorials, and updates from the team.
        </p>
      </div>

      {blogs.length > 0 ? (
        <>
          <div className="grid gap-6 sm:grid-cols-2 lg:grid-cols-3">
            {blogs.map((blog) => (
              <Link
                key={blog.id}
                href={` + blogHref(opts) + `}
                className="group rounded-xl border border-border bg-bg-elevated overflow-hidden hover:border-accent/40 hover:shadow-lg hover:shadow-accent/5 transition-[color,background-color,border-color,box-shadow,opacity,transform] duration-300"
              >
                <div className="h-52 bg-bg-hover overflow-hidden">
                  {blog.image ? (
                    <img
                      src={blog.image}
                      alt={blog.title}
                      width={640}
                      height={416}
                      loading="lazy"
                      decoding="async"
                      className="h-full w-full object-cover group-hover:scale-105 transition-transform duration-500"
                    />
                  ) : (
                    <div className="h-full w-full flex items-center justify-center bg-gradient-to-br from-accent/10 to-accent/5">
                      <span className="text-5xl font-bold text-accent/20">
                        {blog.title.charAt(0)}
                      </span>
                    </div>
                  )}
                </div>
                <div className="p-5">
                  <p className="text-xs text-text-muted mb-2.5">
                    {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
                      month: "short",
                      day: "numeric",
                      year: "numeric",
                    })}
                  </p>
                  <h2 className="font-semibold text-foreground group-hover:text-accent transition-colors line-clamp-2 text-lg leading-snug">
                    {blog.title}
                  </h2>
                  {blog.excerpt && (
                    <p className="mt-2.5 text-sm text-text-secondary line-clamp-3 leading-relaxed">
                      {blog.excerpt}
                    </p>
                  )}
                  <span className="mt-4 inline-block text-xs font-medium text-accent group-hover:text-accent-hover transition-colors">
                    Read more &rarr;
                  </span>
                </div>
              </Link>
            ))}
          </div>

          {/* Pagination */}
          {pages > 1 && (
            <nav aria-label="Blog pages" className="mt-12 flex items-center justify-center gap-2">
              {page > 1 ? (
                <Link
                  href={pageHref(page - 1)}
                  className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary hover:bg-bg-hover hover:text-foreground transition-colors"
                >
                  <ChevronLeft className="h-4 w-4" />
                  Previous
                </Link>
              ) : (
                <span aria-disabled="true" className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary opacity-40">
                  <ChevronLeft className="h-4 w-4" />
                  Previous
                </span>
              )}
              <div className="flex items-center gap-1 px-3">
                {Array.from({ length: pages }).map((_, i) => (
                  <Link
                    key={i + 1}
                    href={pageHref(i + 1)}
                    aria-current={page === i + 1 ? "page" : undefined}
                    className={` + "`" + `flex h-8 w-8 items-center justify-center rounded-lg text-sm font-medium transition-colors ${
                      page === i + 1
                        ? "bg-accent text-accent-fg"
                        : "text-text-secondary hover:bg-bg-hover hover:text-foreground"
                    }` + "`" + `}
                  >
                    {i + 1}
                  </Link>
                ))}
              </div>
              {page < pages ? (
                <Link
                  href={pageHref(page + 1)}
                  className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary hover:bg-bg-hover hover:text-foreground transition-colors"
                >
                  Next
                  <ChevronRight className="h-4 w-4" />
                </Link>
              ) : (
                <span aria-disabled="true" className="flex items-center gap-1 rounded-lg border border-border bg-bg-elevated px-3 py-2 text-sm text-text-secondary opacity-40">
                  Next
                  <ChevronRight className="h-4 w-4" />
                </span>
              )}
            </nav>
          )}
        </>
      ) : (
        <div className="text-center py-20">
          <div className="mx-auto mb-4 flex h-16 w-16 items-center justify-center rounded-2xl bg-bg-elevated border border-border">
            <span className="text-2xl text-text-muted">&#9998;</span>
          </div>
          <h3 className="text-lg font-semibold text-foreground">No posts yet</h3>
          <p className="mt-1 text-sm text-text-muted">
            Blog posts will appear here once published from the admin panel.
          </p>
        </div>
      )}
    </div>
  );
}
`
}

// webBlogDetailPage emits apps/web/app/(marketing)/blog/[slug]/page.tsx.
func webBlogDetailPageStatic() string {
	return `"use client";

import { Suspense, useEffect, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { ArrowLeft, Calendar } from "lucide-react";
import { getPublishedBlog } from "@/lib/blog-api";

// The post arrives as ?slug=, not as a path segment.
//
// This app is a static export: there is no server to render a page per post,
// and the posts are rows in a database the build never sees. So one page is
// built and it reads which post to show at runtime, from the same API the
// server component used to call.
//
// No generateMetadata for the same reason. The page title is the site's rather
// than the post's, which is the one thing given up by not running a server.
type Post = Awaited<ReturnType<typeof getPublishedBlog>>;

// useSearchParams cannot be read while prerendering: the params are not
// known until a browser has a URL. Suspense gives React something to render
// until then, and without it the export fails the whole build.
export default function BlogDetailPage() {
  return (
    <Suspense fallback={<div className="mx-auto max-w-3xl px-6 py-16 text-text-muted">Loading...</div>}>
      <BlogDetail />
    </Suspense>
  );
}

function BlogDetail() {
  const slug = useSearchParams().get("slug") ?? "";
  const [blog, setBlog] = useState<Post | null>(null);
  const [loading, setLoading] = useState(true);

  useEffect(() => {
    let live = true;
    if (!slug) {
      setLoading(false);
      return;
    }
    getPublishedBlog(slug)
      .then((p) => {
        if (live) setBlog(p);
      })
      .finally(() => {
        if (live) setLoading(false);
      });
    return () => {
      live = false;
    };
  }, [slug]);

  if (loading) {
    return <div className="mx-auto max-w-3xl px-6 py-16 text-text-muted">Loading...</div>;
  }
  if (!blog) {
    return (
      <div className="mx-auto max-w-3xl px-6 py-16">
        <p className="text-text-secondary">That post does not exist, or is not published.</p>
        <Link href="/blog" className="mt-4 inline-flex items-center gap-1.5 text-sm text-accent">
          <ArrowLeft className="h-4 w-4" />
          Back to Blog
        </Link>
      </div>
    );
  }

  return (
    <article className="mx-auto max-w-3xl px-6 py-16">
      <Link
        href="/blog"
        className="inline-flex items-center gap-1.5 text-sm text-text-secondary hover:text-foreground transition-colors mb-8"
      >
        <ArrowLeft className="h-4 w-4" />
        Back to Blog
      </Link>

      <header className="mb-10">
        <h1 className="text-3xl sm:text-4xl font-bold tracking-tight leading-tight">
          {blog.title}
        </h1>
        <div className="mt-4 flex items-center gap-2 text-sm text-text-muted">
          <Calendar className="h-4 w-4" />
          <time dateTime={blog.published_at || blog.created_at}>
            {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
              month: "long",
              day: "numeric",
              year: "numeric",
            })}
          </time>
        </div>
      </header>

      {blog.image && (
        <div className="mb-12 rounded-xl overflow-hidden border border-border">
          <img
            src={blog.image}
            alt={blog.title}
            width={1200}
            height={630}
            fetchPriority="high"
            className="w-full h-auto object-cover"
          />
        </div>
      )}

      {/* The API sanitises post HTML when it is stored and again when it serves
          a public post (internal/sanitize), so what arrives here is safe. */}
      <div
        className="prose-blog"
        // biome-ignore lint/security/noDangerouslySetInnerHtml: the API sanitises post HTML, see above.
        dangerouslySetInnerHTML={{ __html: blog.content }}
      />
    </article>
  );
}
`
}

func webBlogDetailPage() string {
	return `import type { Metadata } from "next";
import Link from "next/link";
import { notFound } from "next/navigation";
import { ArrowLeft, Calendar } from "lucide-react";
import { getPublishedBlog } from "@/lib/blog-api";

type Props = { params: Promise<{ slug: string }> };

export const revalidate = 60;

// Each post has its own title, description and share image, rather than the
// site's.
export async function generateMetadata({ params }: Props): Promise<Metadata> {
  const blog = await getPublishedBlog((await params).slug);
  if (!blog) return { title: "Post not found" };
  const description = blog.excerpt ?? undefined;
  return {
    title: blog.title,
    description,
    openGraph: {
      type: "article",
      title: blog.title,
      description,
      publishedTime: blog.published_at ?? undefined,
      images: blog.image ? [blog.image] : undefined,
    },
  };
}

export default async function BlogDetailPage({ params }: Props) {
  const blog = await getPublishedBlog((await params).slug);
  if (!blog) notFound();

  return (
    <article className="mx-auto max-w-3xl px-6 py-16">
      {/* Back link */}
      <Link
        href="/blog"
        className="inline-flex items-center gap-1.5 text-sm text-text-secondary hover:text-foreground transition-colors mb-8"
      >
        <ArrowLeft className="h-4 w-4" />
        Back to Blog
      </Link>

      {/* Title and meta */}
      <header className="mb-10">
        <h1 className="text-3xl sm:text-4xl font-bold tracking-tight leading-tight">
          {blog.title}
        </h1>
        <div className="mt-4 flex items-center gap-2 text-sm text-text-muted">
          <Calendar className="h-4 w-4" />
          <time dateTime={blog.published_at || blog.created_at}>
            {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
              month: "long",
              day: "numeric",
              year: "numeric",
            })}
          </time>
        </div>
      </header>

      {/* Cover image: in the server HTML, so the browser finds it at once */}
      {blog.image && (
        <div className="mb-12 rounded-xl overflow-hidden border border-border">
          <img
            src={blog.image}
            alt={blog.title}
            width={1200}
            height={630}
            fetchPriority="high"
            className="w-full h-auto object-cover"
          />
        </div>
      )}

      {/* Content. The API sanitises post HTML when it is stored and again when
          it serves a public post (internal/sanitize), posts stored before it
          did included, so what arrives here is safe to render. */}
      <div
        className="prose-blog"
        // biome-ignore lint/security/noDangerouslySetInnerHtml: the API sanitises post HTML, see above.
        dangerouslySetInnerHTML={{ __html: blog.content }}
      />

      {/* Bottom nav */}
      <div className="mt-16 pt-8 border-t border-border/50">
        <Link
          href="/blog"
          className="inline-flex items-center gap-1.5 text-sm text-accent hover:text-accent-hover transition-colors font-medium"
        >
          <ArrowLeft className="h-4 w-4" />
          All posts
        </Link>
      </div>
    </article>
  );
}
`
}


// The hero and the section under it, which differ by what the project is.
//
// A project with customers opens with the thing a customer does: make an
// account. A project without them keeps the tour of what was generated, which
// is the right first screen when the only visitor is the person who ran
// `grit new`. Neither version advertises Grit: see TestLandingPageIsAboutTheProject.

// landingSignupImport pulls in signupHref, which knows whether sign-up starts
// at the pricing page or the register form. Only a SaaS project has it.
func landingSignupImport(opts Options) string {
	if !opts.SaaS {
		return ""
	}
	return "import { signupHref } from \"@/lib/after-signup\";\n"
}

func landingHeadline(opts Options) string {
	if opts.SaaS {
		return `<span className="text-foreground">Run your team on</span>{" "}
            <span className="text-accent">` + opts.ProjectName + `</span>`
	}
	return `<span className="text-foreground">Build faster with</span>{" "}
            <span className="text-accent">` + opts.ProjectName + `</span>`
}

func landingSubhead(opts Options) string {
	if opts.SaaS {
		return `Make an account, bring the people you work with, and get on with
            it. Everything your team needs is on one screen.`
	}
	return `A full-stack application powered by Go, React, and the Grit
            framework. Production-ready from day one.`
}

// landingHeroCTAs: the pair of buttons under the headline.
//
// The blog link stays between its markers whichever version this is, because
// `grit remove resource Blog` cuts between them and a 404 in a hero is worse
// than no link at all.
func landingHeroCTAs(opts Options) string {
	if opts.SaaS {
		return `            <Link
              href={signupHref()}
              className="flex items-center gap-2 rounded-lg bg-accent px-6 py-3 text-sm font-semibold text-accent-fg transition-colors hover:bg-accent-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 focus-visible:ring-offset-2"
            >
              Get started <ArrowRight className="h-4 w-4" />
            </Link>
            <Link
              href="/login"
              className="flex items-center gap-2 rounded-lg border border-border bg-background px-6 py-3 text-sm font-semibold text-foreground transition-colors hover:bg-bg-hover focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40 focus-visible:ring-offset-2"
            >
              Sign in
            </Link>
            {/* grit:home:blog-cta-start */}
            <Link
              href="/blog"
              className="rounded-lg px-4 py-3 text-sm font-medium text-text-secondary underline-offset-4 transition-colors hover:text-foreground hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
            >
              Read the Blog
            </Link>
            {/* grit:home:blog-cta-end */}
`
	}
	return `            {/* grit:home:blog-cta-start */}
            <Link
              href="/blog"
              className="flex items-center gap-2 rounded-lg bg-accent px-6 py-3 text-sm font-semibold text-accent-fg hover:bg-accent-hover transition-colors"
            >
              Read the Blog <ArrowRight className="h-4 w-4" />
            </Link>
            {/* grit:home:blog-cta-end */}
            <a
              href={ADMIN_URL}
              className="flex items-center gap-2 rounded-lg border border-border bg-bg-secondary px-6 py-3 text-sm font-semibold text-foreground hover:bg-bg-hover transition-colors"
            >
              Open the admin panel
            </a>
`
}

// landingFeatureSection is what sits under the hero.
//
// For a SaaS it lists what this project actually ships, read off the flags
// that built it, so nothing on it is a promise somebody has to go and keep.
// Not three equal cards in a row: a heading block beside a two-column list,
// which also means a project with two features does not look short of one.
func landingFeatureSection(opts Options) string {
	if !opts.SaaS {
		return nonSaaSFeatureSection()
	}

	items := []string{feature("Accounts that work",
		"Sign up, sign in, reset a password, verify an email. Every session can be ended from any device.")}
	if opts.SaaSOrganizations {
		items = append(items, feature("Your team, in one place",
			"Invite people by email, give each of them a role, and move between organisations without signing out."))
	}
	if opts.SaaSBilling {
		items = append(items, feature("Plans and payment",
			"The tiers on the pricing page are rows you can edit, and checkout is handled by Stripe."))
	}
	items = append(items, feature("Quick on a phone",
		"Pages are rendered on the server, so the first screen arrives before the JavaScript does."))

	return `      {/* What this project ships today. Written from the answers given to
          ` + "`grit new`" + `, so it is true: say more here as you build more. */}
      <section className="border-t border-border/50">
        <div className="mx-auto max-w-5xl px-6 py-24">
          <div className="grid gap-12 lg:grid-cols-[1fr_1.35fr] lg:gap-20">
            <div>
              <h2 className="text-3xl font-bold tracking-tight text-foreground">
                What you get on the first day
              </h2>
              <p className="mt-4 text-base leading-relaxed text-text-secondary">
                All of it works today. Make an account and it is yours in
                about a minute.
              </p>
            </div>
            <dl className="grid gap-x-10 gap-y-9 sm:grid-cols-2">
` + strings.Join(items, "") + `            </dl>
          </div>
        </div>
      </section>
`
}

// feature is one entry in that list: a term and its description, as a
// description list, because that is what it is.
func feature(title, body string) string {
	return `              <div>
                <dt className="text-base font-semibold text-foreground">` + title + `</dt>
                <dd className="mt-2 text-sm leading-relaxed text-text-secondary">
                  ` + body + `
                </dd>
              </div>
`
}

func nonSaaSFeatureSection() string {
	return `      {/* What this project already has. Edit or delete this section: it is here
          so a fresh project is not a blank page, not because it has to be. */}
      <section className="border-t border-border/50">
        <div className="mx-auto max-w-5xl px-6 py-20">
          <h2 className="text-2xl font-bold tracking-tight text-center">
            What{"'"}s included
          </h2>
          <div className="mt-10 grid gap-6 sm:grid-cols-3">
            {[
              {
                icon: Database,
                title: "Go API",
                desc: "Gin and GORM, with JWT auth, roles, file uploads and background jobs.",
              },
              {
                icon: Zap,
                title: "Next.js frontend",
                desc: "App Router, React Query and Tailwind, sharing types with the API.",
              },
              {
                icon: LayoutDashboard,
                title: "Admin panel",
                desc: "A resource-driven dashboard: tables, forms, filters and exports.",
              },
            ].map((f) => (
              <div
                key={f.title}
                className="rounded-xl border border-border bg-bg-elevated p-6 text-left"
              >
                <div className="flex h-9 w-9 items-center justify-center rounded-lg bg-accent/15 border border-accent/20">
                  <f.icon className="h-4.5 w-4.5 text-accent" />
                </div>
                <h3 className="mt-4 font-semibold text-foreground">{f.title}</h3>
                <p className="mt-1.5 text-sm text-text-secondary leading-relaxed">
                  {f.desc}
                </p>
              </div>
            ))}
          </div>
        </div>
      </section>
`
}
