# Names for Chats, Teams, Roles and Agents

Paul set these names on 9 December 2026. Every design document and every piece of new interface text uses them, and older text moves to them when it is next changed (Table 1).

**Table 1** *The Four Names*

| Name | What it means | Example |
| --- | --- | --- |
| Chat | What the person sees and talks to. | "Open the chat", "the chat's title" |
| Team | A group of chats with a lead. | "Instructions for this team" |
| Role | A chat's job in its team, which its role description says. | "The reviewer role" |
| Agent | The AI program working in a chat, such as Claude, Codex or Devin. | "This agent can't take pictures as steering" |

*Note.* The interface never says "member". A chat that belongs to a team is a "chat in this team". Code and stored data may keep the word where renaming them would change a format or a contract, as `team_members` in the bus does.

A chat and its agent are not interchangeable. The person talks to a chat; the chat's agent does the work, and a chat can change its agent without becoming a different chat. When a sentence is about what the program does (reads a file, runs a tool, follows an instruction), its subject is the agent. When it is about what the person sees or chooses, its subject is the chat.
