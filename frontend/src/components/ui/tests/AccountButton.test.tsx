import {afterEach, describe, expect, it, vi} from "vitest";
import {http, HttpResponse} from "msw";
import {render} from "@/test/utils";
import {worker} from "@/test/mocks/worker.ts";
import {MOCK_ACCOUNT} from "@/test/mocks/handlers.ts";
import {signedInHint} from "@/query/signedInHint.ts";
import {AccountButton} from "../AccountButton.tsx";

describe("AccountButton", () => {
    afterEach(() => {
        worker.events.removeAllListeners();
        signedInHint.set(false);
    });

    it("shows the avatar of someone who has signed in on this browser", async () => {
        signedInHint.set(true);
        worker.use(http.get("/api/v1/account", () => HttpResponse.json({
            ...MOCK_ACCOUNT, avatar: {id: 25, name: "pikachu", spriteUrl: "/api/v1/assets/sprites/25.png"},
        })));
        const {container} = render(<AccountButton/>);
        await vi.waitFor(() => expect(container.querySelector("a[aria-label='Your account'] img")?.getAttribute("src"))
            .toBe("/api/v1/assets/sprites/25.png"));
    });

    it("doesn't ask the API about visitors who never signed in", async () => {
        const requests: string[] = [];
        worker.events.on("request:start", ({request}) => {
            requests.push(new URL(request.url).pathname);
        });
        const {container} = render(<AccountButton/>);
        expect(container.querySelector("a[aria-label='Your account'] svg")).not.toBeNull();
        await new Promise((resolve) => setTimeout(resolve, 100));
        expect(requests).not.toContain("/api/v1/account");
    });

    it("forgets a session that has ended", async () => {
        signedInHint.set(true);
        render(<AccountButton/>);
        await vi.waitFor(() => expect(signedInHint.get()).toBe(false));
    });
});
