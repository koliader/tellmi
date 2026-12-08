import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Posts",
  description: "Everything written so far, newest first.",
};

import { AllPostsPage, type IPostsFiltersSeed } from "@/src/screens/Posts/All";

export default async function AllPosts({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;

  const first = (value: string | string[] | undefined) =>
    Array.isArray(value) ? value[0] : value;

  const rawSort = first(params.sort);
  const rawCategory = Number(first(params.categoryId));

  const seed: IPostsFiltersSeed = {
    search: first(params.search) ?? "",
    categoryId:
      Number.isFinite(rawCategory) && rawCategory > 0 ? rawCategory : 0,
    sort: rawSort === "oldest" ? "oldest" : "newest",
  };

  return <AllPostsPage initialFilters={seed} />;
}
