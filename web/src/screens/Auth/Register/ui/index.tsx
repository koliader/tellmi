"use client";

import { tokenStorage } from "@/src/share/api/tokenStorage";
import { useMutation } from "@tanstack/react-query";
import { UsersApiService } from "@/src/share/api/UsersApiService";
import { IAuthRes, IRegisterReq } from "@/src/share/api/model/users";
import { toast } from "@/components/ui/toast";
import { AuthForm } from "@/src/widgets/AuthForm";
import { ApiError, apiErrorMessage } from "@/src/share/api/errors";

const usersApi = new UsersApiService();

export const RegisterPage = () => {
  const mutation = useMutation<IAuthRes, ApiError, IRegisterReq>(
    {
      mutationKey: ["register"],
      // The form also carries username and password, plus the optional email.
      mutationFn: (values) =>
        usersApi.register({
          username: values.username,
          password: values.password,
          ...(values.email ? { email: values.email } : {}),
        }),
      onSuccess(data) {
        tokenStorage.setTokens(data.accessToken, data.refreshToken);
        toast.add({
          title: "Registration",
          description: "Account created!",
        });
        window.location.reload();
      },
      onError(err) {
        toast.add({
          title: "Registration",
          description:
            apiErrorMessage(err) ?? "Registration failed",
        });
      },
    },
  );

  return (
    <AuthForm
      title="Create an account"
      description="Sign up to get started with Tellmi"
      submitLabel="Register"
      loadingLabel="Creating account..."
      alternateLink={{
        label: "Already have an account?",
        href: "/auth/login",
        linkText: "Sign in",
      }}
      showEmail
      mutation={mutation}
    />
  );
};
