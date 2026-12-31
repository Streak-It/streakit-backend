I am creating a backend for my project in Go, gin, ent and postgres.

I want to follow a proper clean code with handler, service, repository, entity, middleware, DTO, interface (Repository, service) for both, validation, error handling, logging, OpenaAi(swagger), etc.

I want to use the best practices for the backend development (Solid principles, Clean code, DRY, KISS, YAGNI, etc.).

A code which a new developer can read and understand easily.


Now what the project is about?

So it is a basic event handling project.

They will be 4 role super admin, admin, partner, attendee.

Super admin will have all the rights to manage the whole system.
Admin will have the rights to manage the events, users, etc.
Partner will have the rights to see there events, users, users feed back
Attendee will have the rights to view the events, users, etc.


When user will login, go to event like(concert, club, etc)
They will do the entry to the app with the ticker, they need to verify that they are there
It will maintain there histroy which event they have attended.
They will make streak, they will get points for that, they will get badges for that which they can share on instagram or other social media.
User can give the feedback to the event, they can give rating also.


Super admin will have the rights to manage the whole system.
They will create the admin and give the access to the admin.
They will block, delete the user, event, admin, partner, etc.
They can create the event


super admin can create the Partner, and events
They can see the events, users, users feed back
they can see only that partner and events which they have created

partner can only see the users feedback and rating and total number of users who have attended the event


This is a just over view of the project, i am sharing a docs you can go through it and ask me any questions you have.

In docs you will see a supabase and other thing

but ignore that for now, we will use postgres for the database.
and for authentication we will use jwt and with simple email and password login .

For now our first goal is to create only the super admin, admin side then we will see the other roles 

I have create a project in GIN, GORM, ENT, Postgresql, docker
I pushed the code on github, in organization with private repo
i want to make it live on vercel tell me a proper flow from which i can do it ?