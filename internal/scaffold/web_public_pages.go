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

// The landing page.
//
// Eight sections inside one frame, which is the whole of the structure: a
// 1200px measure with a rule down each side, a top border on every section,
// and a small accent square where the two cross. That frame is why the page
// reads as one thing rather than as a stack of bands, and it costs four CSS
// utilities (see web_landing_css.go) and nothing else.
//
// The headline is 80px at -0.045em, which is the one place on the page where
// the type does any work. Everything under it is 14px and 15px, because a
// marketing page where four things shout has nothing left to emphasise.
//
// Two decisions worth knowing before editing this:
//
// The primary button is --text-primary on --bg-primary, not the accent. The
// accent is spent on three things only: one word in each heading, the corner
// marks, and the focus ring. A page where the accent is also the button, also
// the links, also the icon tiles is a page with no accent.
//
// The page is tokenised, not written for one theme. A project on mono or
// coral gets the same layout in its own colours.
func webLandingPage(opts Options, hasBlog bool) string {
	src := `import { ArrowRight, ArrowUpRight, Database, LayoutDashboard, Zap } from "lucide-react";
import Link from "next/link";
import { HeroPreview } from "@/components/marketing/hero-preview";
` + landingSignupImport(opts) + `// grit:home:blog-import
import { getPublishedBlogs } from "@/lib/blog-api";
import { DevLinks } from "@/components/dev-links";
import { API_URL } from "@/lib/api-core";

// Where the admin panel is. A triple project runs it on its own port; a double
// has it as a route group in this app. NEXT_PUBLIC_ADMIN_URL overrides both.
const ADMIN_URL = process.env.NEXT_PUBLIC_ADMIN_URL || "{{ADMIN_HREF}}";

// Rendered on the server and refreshed every minute, so the first paint, and
// what a crawler reads, already holds the latest posts.
export const revalidate = 60;

// The marks where a section's top border crosses the frame's rules. Two
// absolutely positioned squares, decorative, hidden below 900px with the
// rules they belong to.
function Corners() {
  return (
    <>
      <i aria-hidden="true" className="grit-corner grit-corner-l" />
      <i aria-hidden="true" className="grit-corner grit-corner-r" />
    </>
  );
}

// The eyebrow over a section heading. Mono, because it is a label rather than
// a sentence, and the braces are there so it reads as one at a glance.
function Eyebrow({ children }: { children: React.ReactNode }) {
  return (
    <p className="font-mono text-xs font-medium uppercase tracking-[0.08em] text-text-muted">
      {"{ "}
      {children}
      {" }"}
    </p>
  );
}

export default async function HomePage() {
  // grit:home:blog-hook-start
  const { blogs } = await getPublishedBlogs(1, 3);
  // grit:home:blog-hook-end

  return (
    <div className="flex flex-col">
      {/* Hero.
          overflow-x-clip, not hidden: the preview's glow is deliberately
          wider than its frame, and at 375px that bled past the viewport and
          gave the whole page a horizontal scrollbar. clip contains it without
          making this section a scroll container. */}
      <section className="relative overflow-x-clip">
        <div aria-hidden="true" className="grit-gridbg" />
        <div className="grit-frame px-6 pb-20 pt-16 text-center sm:pt-24">
` + landingAnnouncement(opts) + `
          <h1 className="mx-auto mt-7 max-w-3xl text-[2.75rem] font-semibold leading-[1.05] tracking-[-0.035em] text-foreground sm:text-6xl lg:text-[5rem] lg:tracking-[-0.045em]">
            ` + landingHeadline(opts) + `
          </h1>

          <p className="mx-auto mt-6 max-w-xl text-base leading-relaxed text-text-secondary sm:text-lg lg:max-w-2xl lg:text-xl">
            ` + landingSubhead(opts) + `
          </p>

          <div className="mt-9 flex flex-col items-center justify-center gap-3 sm:flex-row">
` + landingHeroCTAs(opts) + `          </div>

` + landingHeroFootnote(opts) + `
          {/* The product itself. Its own components, its own tokens, and
              nothing in it that the dashboard does not really show. */}
          <div className="mt-16 sm:mt-20">
            <HeroPreview />
          </div>
        </div>
      </section>

      {/* What it is built on. A quiet strip rather than a logo wall: the
          logos would be other people's trademarks on your front page, and
          the names carry the same information. */}
      <section className="relative border-t border-border">
        <div className="grit-frame flex flex-wrap items-center justify-center gap-x-4 gap-y-2 px-6 py-5 sm:justify-start">
          <Corners />
          <span className="font-mono text-xs font-medium uppercase tracking-[0.08em] text-text-muted">
            Built on
          </span>
          {["Go", "Gin", "GORM", "Next.js", "React Query", "Tailwind"].map((name, index) => (
            <span key={name} className="flex items-center gap-4">
              {index > 0 && (
                <span aria-hidden="true" className="text-border-strong">
                  /
                </span>
              )}
              <span className="font-mono text-xs text-text-secondary">{name}</span>
            </span>
          ))}
        </div>
      </section>

` + landingFeatureSection(opts) + `
      {/* grit:home:blog-start */}
      {/* Recent posts */}
      <section className="relative border-t border-border bg-bg-secondary/40">
        <div className="grit-frame px-6 py-20 sm:py-24">
          <Corners />
          <div className="flex flex-wrap items-end justify-between gap-6">
            <div>
              <Eyebrow>Blog</Eyebrow>
              <h2 className="mt-3 text-3xl font-semibold tracking-[-0.03em] text-foreground sm:text-4xl">
                Recent posts
              </h2>
              <p className="mt-2 text-sm text-text-secondary">Latest articles and updates.</p>
            </div>
            <Link
              href="/blog"
              className="inline-flex h-10 items-center gap-2 rounded-[10px] border border-border-strong px-4 text-sm font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
            >
              View all posts <ArrowRight className="h-4 w-4" aria-hidden="true" />
            </Link>
          </div>

          {blogs.length > 0 ? (
            <div className="mt-10 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
              {blogs.map((blog) => (
                <Link
                  key={blog.id}
                  href={` + blogHref(opts) + `}
                  className="group flex flex-col overflow-hidden rounded-2xl border border-border bg-bg-elevated transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
                >
                  <div className="aspect-[16/10] overflow-hidden bg-bg-tertiary">
                    {blog.image ? (
                      <img
                        src={blog.image}
                        alt=""
                        width={640}
                        height={400}
                        loading="lazy"
                        decoding="async"
                        className="h-full w-full object-cover transition-transform duration-500 group-hover:scale-[1.03]"
                      />
                    ) : (
                      // No picture is not a reason for a grey rectangle. The
                      // post's own title, set in mono on the page's own
                      // surface, is a thumbnail that cannot be wrong.
                      <div className="flex h-full w-full items-center bg-bg-secondary p-5">
                        <span className="line-clamp-3 font-mono text-sm leading-relaxed text-text-muted">
                          {blog.title}
                        </span>
                      </div>
                    )}
                  </div>
                  <div className="flex flex-1 flex-col p-5">
                    <p className="font-mono text-[11px] uppercase tracking-[0.06em] text-text-muted">
                      {new Date(blog.published_at || blog.created_at).toLocaleDateString("en-US", {
                        month: "short",
                        day: "numeric",
                        year: "numeric",
                      })}
                    </p>
                    <h3 className="mt-2 line-clamp-2 text-base font-semibold tracking-[-0.01em] text-foreground">
                      {blog.title}
                    </h3>
                    {blog.excerpt && (
                      <p className="mt-2 line-clamp-2 text-sm leading-relaxed text-text-secondary">
                        {blog.excerpt}
                      </p>
                    )}
                  </div>
                </Link>
              ))}
            </div>
          ) : (
            <div className="mt-10 rounded-2xl border border-dashed border-border-strong px-6 py-12 text-center">
              <p className="text-sm text-text-muted">
                No posts yet. Write the first one in the admin panel.
              </p>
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

      {/* The last word. Grid behind it, like the hero, so the page closes the
          way it opened. */}
      <section className="relative overflow-x-clip border-t border-border">
        <div aria-hidden="true" className="grit-gridbg" />
        <div className="grit-frame px-6 py-24 text-center sm:py-28">
          <Corners />
          <h2 className="mx-auto max-w-2xl text-3xl font-semibold leading-[1.08] tracking-[-0.03em] text-foreground sm:text-5xl sm:tracking-[-0.04em]">
            ` + landingClosingHeadline(opts) + `
          </h2>
          <p className="mx-auto mt-5 max-w-md text-base text-text-secondary">
            ` + landingClosingBody(opts) + `
          </p>
          <div className="mt-9 flex flex-col items-center justify-center gap-3 sm:flex-row">
` + landingClosingCTAs(opts) + `          </div>
        </div>
      </section>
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
                  <span className="mt-4 inline-block text-xs font-medium text-accent-text group-hover:text-accent-text-hover transition-colors">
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
                  <span className="mt-4 inline-block text-xs font-medium text-accent-text group-hover:text-accent-text-hover transition-colors">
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
          className="inline-flex items-center gap-1.5 text-sm text-accent-text hover:text-accent-text-hover transition-colors font-medium"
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

// landingAnnouncement is the pill above the headline.
//
// Every marketing page has one and most of them say nothing. This one states
// something that is true of the project the moment it is generated, and links
// to the screen that proves it, so a reader who clicks is not disappointed
// and whoever edits it has a pattern to follow.
//
// Not a "NEW" chip and not a version number. Both are claims about recency
// that stop being true the week after, and nothing in the scaffold knows when
// anybody last shipped.
func landingAnnouncement(opts Options) string {
	if opts.SaaS {
		return `          <Link
            href="/login"
` + landingAnnouncementBody("Sign in with a passkey, a magic link or a password") + `          </Link>
`
	}
	return `          <a
            href={ADMIN_URL}
` + landingAnnouncementBody("Every table you generate comes with an admin screen") + `          </a>
`
}

// landingAnnouncementBody is the pill's inside, shared by both versions so
// the two cannot drift apart on a class.
func landingAnnouncementBody(text string) string {
	return `            className="group inline-flex items-center gap-2 rounded-full border border-border bg-bg-secondary py-1.5 pl-4 pr-3 text-sm text-text-secondary transition-colors hover:border-border-strong hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
          >
            ` + text + `
            <ArrowRight
              aria-hidden="true"
              className="h-3.5 w-3.5 text-text-muted transition-transform duration-150 group-hover:translate-x-0.5"
            />
`
}

func landingHeadline(opts Options) string {
	if opts.SaaS {
		return `Run your team on{" "}
            <span className="grit-accent-text">` + opts.ProjectName + `</span>`
	}
	return `Build faster with{" "}
            <span className="grit-accent-text">` + opts.ProjectName + `</span>`
}

func landingSubhead(opts Options) string {
	if opts.SaaS {
		return `Make an account, bring the people you work with, and get on with
            it. Everything your team needs is on one screen.`
	}
	return `A full-stack application powered by Go, React and the Grit
            framework. Production-ready from day one.`
}

// landingHeroCTAs: the pair of buttons under the headline.
//
// The first is --text-primary on --bg-primary rather than the accent. See the
// note on webLandingPage: the accent does three jobs on this page and being
// the button is not one of them.
//
// The blog link stays between its markers whichever version this is, because
// `grit remove resource Blog` cuts between them and a 404 in a hero is worse
// than no link at all.
func landingHeroCTAs(opts Options) string {
	if opts.SaaS {
		return `            <Link
              href={signupHref()}
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Create your account
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </Link>
            {/* grit:home:blog-cta-start */}
            <Link
              href="/blog"
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Read the blog
            </Link>
            {/* grit:home:blog-cta-end */}
`
	}
	return `            {/* grit:home:blog-cta-start */}
            <Link
              href="/blog"
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Read the blog
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </Link>
            {/* grit:home:blog-cta-end */}
            <a
              href={ADMIN_URL}
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Open the admin panel
            </a>
`
}

// landingHeroFootnote is the line under the buttons. Only on a SaaS, where
// there is a sign-in to send an existing customer to; a project with no
// customer accounts has nowhere for that sentence to point.
func landingHeroFootnote(opts Options) string {
	if !opts.SaaS {
		return ""
	}
	return `          <p className="mt-5 text-sm text-text-muted">
            Already have an account?{" "}
            <Link
              href="/login"
              className="font-medium text-foreground underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background"
            >
              Log in
            </Link>
          </p>

`
}

// landingFeatureSection is what sits under the strip.
//
// For a SaaS it lists what this project actually ships, read off the flags
// that built it, so nothing on it is a promise somebody has to go and keep.
// For everything else it is the three pieces of the stack, each with the port
// it runs on, which is the one detail that turns a claim into a thing you can
// go and look at.
func landingFeatureSection(opts Options) string {
	if !opts.SaaS {
		return nonSaaSFeatureSection(opts)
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
      <section className="relative border-t border-border">
        <div className="grit-frame px-6 py-20 sm:py-24">
          <Corners />
          <div className="grid gap-12 lg:grid-cols-[1fr_1.35fr] lg:gap-20">
            <div>
              <Eyebrow>What&apos;s included</Eyebrow>
              <h2 className="mt-3 text-3xl font-semibold leading-[1.1] tracking-[-0.03em] text-foreground sm:text-4xl">
                What you get on{" "}
                <span className="grit-accent-text">the first day</span>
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

// nonSaaSFeatureSection is the three pieces of the stack.
//
// Each card carries the port its thing listens on, and the whole card is a
// link to it, so the section is a way into the running project rather than a
// description of one. In a double the admin has no port of its own: it is a
// route group in this app, and the card says so.
func nonSaaSFeatureSection(opts Options) string {
	adminPort := ":3001"
	if opts.ShouldEmbedAdmin() {
		adminPort = "/admin"
	}

	return `      {/* The three pieces, each linking to the thing it describes. Edit or
          delete this section: it is here so a fresh project is not a blank
          page, not because it has to be. */}
      <section className="relative border-t border-border">
        <div className="grit-frame px-6 py-20 sm:py-24">
          <Corners />
          <div className="max-w-2xl">
            <Eyebrow>What&apos;s included</Eyebrow>
            <h2 className="mt-3 text-3xl font-semibold leading-[1.1] tracking-[-0.03em] text-foreground sm:text-4xl lg:text-[3.25rem] lg:tracking-[-0.04em]">
              One stack,{" "}
              <span className="grit-accent-text">already wired together.</span>
            </h2>
            <p className="mt-4 text-base leading-relaxed text-text-secondary">
              The API, the web app and the admin panel share one set of types,
              so a field you add in Go turns up in all three.
            </p>
          </div>

          <div className="mt-12 grid gap-5 sm:grid-cols-2 lg:grid-cols-3">
            {[
              {
                icon: Database,
                title: "Go API",
                desc: "Gin and GORM, with JWT auth, roles, file uploads and background jobs.",
                port: ":8080",
                href: API_URL,
                external: true,
              },
              {
                icon: Zap,
                title: "Next.js frontend",
                desc: "App Router, React Query and Tailwind, sharing types with the API.",
                port: ":3000",
                href: "/",
                external: false,
              },
              {
                icon: LayoutDashboard,
                title: "Admin panel",
                desc: "A resource-driven dashboard: tables, forms, filters and exports.",
                port: "` + adminPort + `",
                href: ADMIN_URL,
                external: true,
              },
            ].map((item) => {
              const Icon = item.icon;
              const body = (
                <>
                  <span className="inline-flex h-9 w-9 items-center justify-center rounded-lg border border-accent-line bg-accent-soft">
                    <Icon className="h-4 w-4 text-accent" aria-hidden="true" />
                  </span>
                  <h3 className="mt-5 text-base font-semibold text-foreground">{item.title}</h3>
                  <p className="mt-2 flex-1 text-sm leading-relaxed text-text-secondary">
                    {item.desc}
                  </p>
                  <span className="mt-5 inline-flex items-center gap-1.5 font-mono text-xs text-text-muted">
                    {item.port}
                    <ArrowUpRight
                      aria-hidden="true"
                      className="h-3.5 w-3.5 transition-transform duration-150 group-hover:-translate-y-0.5 group-hover:translate-x-0.5"
                    />
                  </span>
                </>
              );
              const className =
                "group flex flex-col rounded-2xl border border-border bg-bg-secondary p-6 text-left transition-colors hover:border-border-strong focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background";

              return item.external ? (
                <a key={item.title} href={item.href} className={className}>
                  {body}
                </a>
              ) : (
                <Link key={item.title} href={item.href} className={className}>
                  {body}
                </Link>
              );
            })}
          </div>
        </div>
      </section>
`
}

// landingClosingHeadline, landingClosingBody and landingClosingCTAs are the
// last section. A SaaS closes by asking for the account; anything else closes
// by pointing at the two places the operator actually works.
func landingClosingHeadline(opts Options) string {
	if opts.SaaS {
		return `Your account takes{" "}
            <span className="grit-accent-text">a minute.</span>`
	}
	return `Everything is{" "}
            <span className="grit-accent-text">already running.</span>`
}

func landingClosingBody(opts Options) string {
	if opts.SaaS {
		return `Sign up with an email address, a passkey or a magic link. No card needed.`
	}
	return `Generate a resource and it appears in the API, the admin panel and
            the shared types at once.`
}

func landingClosingCTAs(opts Options) string {
	primary := `            <a
              href={ADMIN_URL}
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Open the admin panel
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </a>
            <a
              href={API_URL + "/docs"}
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Read the API docs
            </a>
`
	if !opts.SaaS {
		return primary
	}
	return `            <Link
              href={signupHref()}
              className="group inline-flex h-12 w-full items-center justify-center gap-2 rounded-xl bg-foreground px-5 text-[15px] font-medium text-background transition-colors hover:bg-foreground/[0.86] focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Sign up free
              <ArrowRight
                aria-hidden="true"
                className="h-4 w-4 transition-transform duration-150 group-hover:translate-x-0.5"
              />
            </Link>
            <Link
              href="/login"
              className="inline-flex h-12 w-full items-center justify-center rounded-xl border border-border-strong px-5 text-[15px] font-medium text-foreground transition-colors hover:bg-bg-tertiary focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent focus-visible:ring-offset-2 focus-visible:ring-offset-background sm:w-auto"
            >
              Log in
            </Link>
`
}
