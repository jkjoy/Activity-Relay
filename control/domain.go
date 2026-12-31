package control

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/yukimochi/Activity-Relay/models"
)

func domainCmdInit() *cobra.Command {
	var domain = &cobra.Command{
		Use:   "domain",
		Short: "Manage subscriber domains",
		Long:  "List all subscribers, set/unset domains as limited or blocked and unfollow domains.",
	}

	var domainList = &cobra.Command{
		Use:   "list [flags]",
		Short: "List domains",
		Long:  "List domains filtered by provided type.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return InitProxyE(listDomains, cmd, args)
		},
	}
	domainList.Flags().StringP("type", "t", "subscriber", "domain type [subscriber,limited,blocked,unreachable]")
	domain.AddCommand(domainList)

	var domainSet = &cobra.Command{
		Use:   "set [flags]",
		Short: "Set domains as limited or blocked",
		Long:  "Set domains as limited or blocked.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return InitProxyE(setDomainType, cmd, args)
		},
	}
	domainSet.Flags().StringP("type", "t", "", "Apply domain type [limited,blocked]")
	domainSet.MarkFlagRequired("type")
	domain.AddCommand(domainSet)

	var domainUnset = &cobra.Command{
		Use:   "unset [flags]",
		Short: "Unset domains as limited or blocked",
		Long:  "Unset domains as limited or blocked.",
		Args:  cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return InitProxyE(unsetDomainType, cmd, args)
		},
	}
	domainUnset.Flags().StringP("type", "t", "", "Apply domain type [limited,blocked]")
	domainUnset.MarkFlagRequired("type")
	domain.AddCommand(domainUnset)

	var domainUnfollow = &cobra.Command{
		Use:   "unfollow [flags]",
		Short: "Send unfollow requests for provided domains",
		Long:  "Send unfollow requests for provided domains.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return InitProxyE(unfollowDomains, cmd, args)
		},
	}
	domain.AddCommand(domainUnfollow)

	var domainPrune = &cobra.Command{
		Use:   "prune",
		Short: "Delete all unreachable federated domains",
		Long:  "Remove all subscribed/followed domains currently marked as unreachable.",
		RunE: func(cmd *cobra.Command, args []string) error {
			return InitProxyE(pruneUnreachableDomains, cmd, args)
		},
	}
	domain.AddCommand(domainPrune)

	return domain
}

func createUnfollowToSubscriberRequest(subscriber models.Subscriber) error {
	activity := models.Activity{
		Context: []string{"https://www.w3.org/ns/activitystreams", "https://w3id.org/security/v1"},
		ID:      subscriber.ActivityID,
		Actor:   subscriber.ActorID,
		Type:    "Follow",
		Object:  "https://www.w3.org/ns/activitystreams#Public",
	}

	resp := activity.GenerateReply(RelayActor, activity, "Reject")
	jsonData, _ := json.Marshal(&resp)
	enqueueRegisterActivity(subscriber.InboxURL, jsonData)

	return nil
}

func createUnfollowToFollowerRequest(follower models.Follower) error {
	activity := models.Activity{
		Context: []string{"https://www.w3.org/ns/activitystreams", "https://w3id.org/security/v1"},
		ID:      follower.ActivityID,
		Actor:   follower.ActorID,
		Type:    "Follow",
		Object:  RelayActor.ID,
	}

	resp := activity.GenerateReply(RelayActor, activity, "Reject")
	jsonData, _ := json.Marshal(&resp)
	enqueueRegisterActivity(follower.InboxURL, jsonData)

	return nil
}

func listDomains(cmd *cobra.Command, _ []string) error {
	var count int
	switch cmd.Flag("type").Value.String() {
	case "limited":
		cmd.Println(" - Limited domains:")
		for _, domain := range RelayState.LimitedDomainsSnapshot() {
			count = count + 1
			cmd.Println(domain)
		}
	case "blocked":
		cmd.Println(" - Blocked domains:")
		for _, domain := range RelayState.BlockedDomainsSnapshot() {
			count = count + 1
			cmd.Println(domain)
		}
	case "unreachable":
		cmd.Println(" - Unreachable domains:")
		allDomains := collectAllJoinedDomains()
		healthMap, _ := models.LoadInstanceHealthMap(RelayState.RedisClient, allDomains)
		for _, domain := range allDomains {
			if h, ok := healthMap[domain]; ok && h.Status == models.HealthStatusUnreachable {
				count = count + 1
				cmd.Println(fmt.Sprintf("[!] %s (fails=%d, error=%s)", domain, h.FailCount, h.LastError))
			}
		}
	default:
		cmd.Println(" - Subscriber list:")
		subscribers := RelayState.SubscribersSnapshot()
		for _, subscriber := range subscribers {
			count = count + 1
			cmd.Println("[*] " + subscriber.Domain)
		}
		cmd.Println(" - Follower list:")
		followers := RelayState.FollowersSnapshot()
		for _, follower := range followers {
			count = count + 1
			if follower.MutuallyFollow {
				cmd.Println("[*] " + follower.Domain)
			} else {
				cmd.Println("[-] " + follower.Domain)
			}
		}
	}
	cmd.Println(fmt.Sprintf("Total: %d", count))

	return nil
}

func setDomainType(cmd *cobra.Command, args []string) error {
	switch cmd.Flag("type").Value.String() {
	case "limited":
		for _, domain := range args {
			RelayState.SetLimitedDomain(domain, true)
			cmd.Println("Set [" + domain + "] as limited domain")
		}
	case "blocked":
		for _, domain := range args {
			RelayState.SetBlockedDomain(domain, true)
			if sub := RelayState.SelectSubscriber(domain); sub != nil {
				createUnfollowToSubscriberRequest(*sub)
				RelayState.DelSubscriber(sub.Domain)
			}
			if fol := RelayState.SelectFollower(domain); fol != nil {
				createUnfollowToFollowerRequest(*fol)
				RelayState.DelFollower(fol.Domain)
			}
			cmd.Println("Set [" + domain + "] as blocked domain")
		}
	default:
		cmd.Println("Invalid type provided: " + cmd.Flag("type").Value.String())
	}

	return nil
}

func unsetDomainType(cmd *cobra.Command, args []string) error {
	switch cmd.Flag("type").Value.String() {
	case "limited":
		for _, domain := range args {
			RelayState.SetLimitedDomain(domain, false)
			cmd.Println("Unset [" + domain + "] as limited domain")
		}
	case "blocked":
		for _, domain := range args {
			RelayState.SetBlockedDomain(domain, false)
			cmd.Println("Unset [" + domain + "] as blocked domain")
		}
	default:
		cmd.Println("Invalid type provided: " + cmd.Flag("type").Value.String())
	}

	return nil
}

func unfollowDomains(cmd *cobra.Command, args []string) error {
	subscriptions := RelayState.SubscribersSnapshot()
	followers := RelayState.FollowersSnapshot()
	for _, domain := range args {
		switch {
		case contains(subscriptions, domain):
			subscription := RelayState.SelectSubscriber(domain)
			if subscription == nil {
				cmd.Println("Domain [" + domain + "] is no longer subscribed")
				continue
			}
			createUnfollowToSubscriberRequest(*subscription)
			RelayState.DelSubscriber(subscription.Domain)
			cmd.Println("Unfollow [" + subscription.Domain + "]")
		case contains(followers, domain):
			follower := RelayState.SelectFollower(domain)
			if follower == nil {
				cmd.Println("Domain [" + domain + "] is no longer followed")
				continue
			}
			createUnfollowToFollowerRequest(*follower)
			RelayState.DelFollower(follower.Domain)
			cmd.Println("Unfollow [" + follower.Domain + "]")
		default:
			cmd.Println("Invalid domain provided: " + domain)
		}
	}
	return nil
}

func collectAllJoinedDomains() []string {
	seen := make(map[string]struct{})
	var domains []string
	for _, sub := range RelayState.SubscribersSnapshot() {
		if _, ok := seen[sub.Domain]; !ok {
			seen[sub.Domain] = struct{}{}
			domains = append(domains, sub.Domain)
		}
	}
	for _, fol := range RelayState.FollowersSnapshot() {
		if _, ok := seen[fol.Domain]; !ok {
			seen[fol.Domain] = struct{}{}
			domains = append(domains, fol.Domain)
		}
	}
	return domains
}

func pruneUnreachableDomains(cmd *cobra.Command, _ []string) error {
	allDomains := collectAllJoinedDomains()
	healthMap, err := models.LoadInstanceHealthMap(RelayState.RedisClient, allDomains)
	if err != nil {
		return err
	}
	pruned := 0
	for _, domain := range allDomains {
		if h, ok := healthMap[domain]; ok && h.Status == models.HealthStatusUnreachable {
			if sub := RelayState.SelectSubscriber(domain); sub != nil {
				RelayState.DelSubscriber(sub.Domain)
			}
			if fol := RelayState.SelectFollower(domain); fol != nil {
				RelayState.DelFollower(fol.Domain)
			}
			cmd.Println("Pruned unreachable domain [" + domain + "]")
			pruned++
		}
	}
	cmd.Println(fmt.Sprintf("Pruned Total: %d", pruned))
	return nil
}
