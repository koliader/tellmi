import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Categories · Admin",
  description: "Create, rename and organize categories.",
};

import { AdminCategories } from "@/src/screens/Admin/Categories";

export default function AdminCategoriesPage() {
  return <AdminCategories />;
}
