import type { Metadata } from "next";

export const metadata: Metadata = {
  title: "Users · Admin",
  description: "View and block community members.",
};

import { AdminUsers } from "@/src/screens/Admin/Users";

export default function AdminUsersPage() {
  return <AdminUsers />;
}
