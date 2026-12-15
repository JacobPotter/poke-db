import {useMutation} from "@tanstack/react-query";
import {
    confirmNewsletter,
    subscribeToNewsletter,
    unsubscribeFromNewsletter
} from "@/query/api/newsletter.ts";

export const useSubscribe = () => useMutation({mutationFn: subscribeToNewsletter});

export const useConfirmNewsletter = () => useMutation({mutationFn: confirmNewsletter});

export const useUnsubscribe = () => useMutation({mutationFn: unsubscribeFromNewsletter});
