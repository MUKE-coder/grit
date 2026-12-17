package plugin

// The team, on the dashboard.
//
// The scaffold's dashboard leaves two markers for whatever the project has
// installed, because the core writer cannot know whether organisations exist.
// This is what multitenancy puts in them: a tile with the number of people in
// the organisation, and a panel listing them with a way to invite another.
//
// Both read the real membership. The alternative, a tile reading "12 members"
// on a project with one, is the thing the dashboard was built to avoid.

// mtWebDashboardCards emits apps/web/components/dashboard/TeamCard.tsx.
func mtWebDashboardCards() string {
	return `"use client";

import Link from "next/link";
import { useQuery } from "@tanstack/react-query";
import { Users } from "lucide-react";
import { orgClient } from "@/lib/organization-client";
import { useOrganizationChoice } from "@/hooks/use-organizations";
import { StatTile, StatTileSkeleton } from "./stat-tile";
import { Panel, PanelRowSkeleton } from "./panel";

interface Member {
  user_id: string;
  first_name: string;
  last_name: string;
  email: string;
  role: string;
}

// Everybody in the organisation that is currently selected.
//
// Disabled until there is one: a tenant-scoped request with no scope answers
// 400, and firing it anyway puts an error in the console of a page that is
// working correctly.
function useMembers() {
  const { active } = useOrganizationChoice();
  const organizationID = active?.id ?? "";
  const query = useQuery<Member[]>({
    queryKey: ["organization", organizationID, "members"],
    enabled: organizationID !== "",
    staleTime: 60 * 1000,
    queryFn: async () => {
      const { data } = await orgClient.get("/api/organizations/" + organizationID + "/members");
      return data.data ?? [];
    },
  });
  return { organization: active, ...query };
}

function initials(member: Member): string {
  const first = (member.first_name || member.email || "?").trim();
  const last = (member.last_name || "").trim();
  return ((first[0] ?? "?") + (last[0] ?? "")).toUpperCase();
}

function fullName(member: Member): string {
  const name = (member.first_name + " " + member.last_name).trim();
  return name === "" ? member.email : name;
}

/** The headcount, as one of the dashboard's tiles. */
export function TeamStat() {
  const { organization, data: members, isLoading } = useMembers();

  if (isLoading) {
    return <StatTileSkeleton />;
  }

  const count = members?.length ?? 0;
  return (
    <StatTile
      label="Team"
      value={count === 1 ? "1 person" : count + " people"}
      hint={organization?.name ?? "No organisation yet"}
      icon={Users}
      href="/organization"
    />
  );
}

/** The same people, listed, with the way to add another. */
export function TeamCard() {
  const { data: members, isLoading, isError } = useMembers();

  return (
    <Panel
      title="Your team"
      action={
        <Link
          href="/organization"
          className="-mr-2 rounded-lg px-2 py-1.5 text-sm font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
        >
          Invite someone
        </Link>
      }
    >
      {isLoading ? <PanelRowSkeleton /> : null}

      {isError ? (
        <p role="alert" className="text-sm text-danger-text">
          The team did not load. Refresh the page and try again.
        </p>
      ) : null}

      {members && members.length === 0 ? (
        <p className="text-sm leading-relaxed text-text-secondary">
          Only you so far. Invite the people you work with and they will
          appear here.
        </p>
      ) : null}

      {members && members.length > 0 ? (
        <ul className="space-y-3">
          {members.slice(0, 5).map((member) => (
            <li key={member.user_id} className="flex items-center gap-3">
              <span
                aria-hidden="true"
                className="flex h-9 w-9 shrink-0 items-center justify-center rounded-full bg-accent/10 text-xs font-semibold text-accent-text"
              >
                {initials(member)}
              </span>
              <span className="min-w-0 flex-1">
                <span className="block truncate text-sm font-medium text-foreground">
                  {fullName(member)}
                </span>
                <span className="block truncate text-sm text-text-secondary">{member.email}</span>
              </span>
              <span className="shrink-0 rounded-full border border-border px-2.5 py-0.5 text-xs font-medium capitalize text-text-secondary">
                {member.role}
              </span>
            </li>
          ))}
        </ul>
      ) : null}

      {members && members.length > 5 ? (
        <p className="mt-4 text-sm text-text-secondary">
          and {members.length - 5} more.{" "}
          <Link
            href="/organization"
            className="rounded font-medium text-accent-text underline-offset-4 hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent/40"
          >
            See everybody
          </Link>
        </p>
      ) : null}
    </Panel>
  );
}
`
}
